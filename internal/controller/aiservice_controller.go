/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"errors"
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	certmanagerv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/splunk/splunk-ai-operator/internal/controller/common"
	telemetry "github.com/splunk/splunk-ai-operator/internal/telemetry"
	"github.com/splunk/splunk-ai-operator/pkg/ai/features"
	"github.com/splunk/splunk-ai-operator/pkg/ai/features/agentruntime"
	featurecommon "github.com/splunk/splunk-ai-operator/pkg/ai/features/common"
	"github.com/splunk/splunk-ai-operator/pkg/config"
)

// aiServiceFinalizer was added by early builds (2025-08) and is no longer added;
// the operator only removes it, so such AIServices can still be deleted.
const aiServiceFinalizer = "ai.splunk.com/aiservice-protect"

const agentRuntimeRequeueDelay = 5 * time.Second

// AIServiceReconciler reconciles a AIService object
type AIServiceReconciler struct {
	client.Client
	Scheme    *runtime.Scheme
	Recorder  record.EventRecorder
	Config    *config.OperatorConfig // injected runtime config
	apiReader client.Reader
}

type slimResourceClient struct {
	client.Client
	reader client.Reader
}

func (c slimResourceClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	return c.reader.Get(ctx, key, obj, opts...)
}

func (c slimResourceClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	return c.reader.List(ctx, list, opts...)
}

type runtimeDeploymentClient struct {
	client.Client
	reader client.Reader
}

func (c runtimeDeploymentClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if _, ok := obj.(*appsv1.Deployment); ok {
		return c.reader.Get(ctx, key, obj, opts...)
	}
	return c.Client.Get(ctx, key, obj, opts...)
}

// +kubebuilder:rbac:groups=ai.splunk.com,resources=aiservices,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ai.splunk.com,resources=aiservices/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=ai.splunk.com,resources=aiservices/finalizers,verbs=update
// +kubebuilder:rbac:groups=cert-manager.io,resources=certificates,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=opentelemetry.io,resources=opentelemetrycollectors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=servicemonitors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=prometheusrules,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=podmonitors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=replicasets,verbs=get;list;watch
// +kubebuilder:rbac:groups=discovery.k8s.io,resources=endpointslices,verbs=get;list;watch
// +kubebuilder:rbac:groups=apps,resources=statefulsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=autoscaling,resources=horizontalpodautoscalers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=policy,resources=poddisruptionbudgets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=pods,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=endpoints,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=serviceaccounts,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=secrets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=postgresql.cnpg.io,resources=clusters,verbs=get
// The event recorders write Events on AIServices and AIPlatforms in their own namespaces.
// +kubebuilder:rbac:groups=core,resources=events,verbs=create;patch
// +kubebuilder:rbac:groups="core",resources=configmaps,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="monitoring",resources=servicemonitors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=roles,verbs=create;get;list;watch;update;patch;delete
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=rolebindings,verbs=create;get;list;watch;update;patch;delete

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the AIService object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.20.4/pkg/reconcile
func (r *AIServiceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	// Use V(1) for verbose logging - reduces noise in production
	log.V(1).Info("Reconciling AIService", "name", req.Name, "namespace", req.Namespace)

	// telemetry scope
	scope := telemetry.Scope{
		Namespace: req.Namespace,
		Name:      req.Name,
		Kind:      "AIService",
		Feature:   "unknown",
	}
	ctx = telemetry.WithScope(ctx, scope)
	totalStart := time.Now()
	defer func() { telemetry.ObserveReconcileStage(ctx, "total", totalStart) }()

	// fetch
	fetchStart := time.Now()
	ai := &aiv1.AIService{}
	if err := r.Get(ctx, req.NamespacedName, ai); err != nil {
		telemetry.ObserveReconcileStage(ctx, "fetch", fetchStart)
		if client.IgnoreNotFound(err) != nil {
			telemetry.ObserveReconcileError(ctx, "get")
			telemetry.ObserveReconcileResult(ctx, "error")
			return ctrl.Result{}, err
		}
		// deleted already
		telemetry.ObserveReconcileResult(ctx, "success")
		return ctrl.Result{}, nil
	}
	telemetry.ObserveReconcileStage(ctx, "fetch", fetchStart)

	// update scope with feature name
	featureName := ai.Spec.Feature.Name
	if featureName == "" {
		featureName = "unknown"
	}
	ctx = telemetry.WithScope(ctx, telemetry.Scope{
		Namespace: req.Namespace,
		Name:      req.Name,
		Kind:      "AIService",
		Feature:   featureName,
	})

	// Deletion (MPR-202): the operator adds no finalizer and runs no cleanup. Every
	// object a feature creates is owned through a controller reference, so garbage
	// collection removes it, and customer-managed data (the PostgreSQL database and its
	// checkpoints, referenced Secrets, PVCs, model artifacts) is never touched. An
	// AIService still carrying the finalizer an early build added is released at once.
	if ai.DeletionTimestamp != nil {
		if containsString(ai.Finalizers, aiServiceFinalizer) {
			ai.Finalizers = removeString(ai.Finalizers, aiServiceFinalizer)
			if err := r.Update(ctx, ai); err != nil {
				return ctrl.Result{}, client.IgnoreNotFound(err)
			}
		}
		telemetry.ObserveReconcileResult(ctx, "success")
		return ctrl.Result{}, nil
	}

	// feature handler init
	factoryInit := time.Now()
	factory, ok := features.FeatureFactories[featureName]
	telemetry.ObserveReconcileStage(ctx, "factory_lookup", factoryInit)
	if !ok {
		log.Error(nil, "No factory registered for feature", "feature", featureName)
		telemetry.ObserveReconcileError(ctx, "factory_lookup")
		telemetry.ObserveReconcileResult(ctx, "error")
		// requeue to avoid hot looping if spec is wrong - small delay
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}

	handlerInit := time.Now()
	featureClient := r.Client
	if r.apiReader != nil {
		switch featureName {
		case "slim":
			// Trust repair can race with the Deployment and Service caches. Read
			// current resources before deciding whether to restore SLIM traffic.
			featureClient = slimResourceClient{Client: r.Client, reader: r.apiReader}
		case "agentruntime":
			// A fast rollback can request a template still visible in the cache.
			// Read the stored Deployment so the change is not mistaken for a no-op.
			featureClient = runtimeDeploymentClient{Client: r.Client, reader: r.apiReader}
		}
	}
	handler, err := factory.New(ctx, featureClient, r.Scheme, ai, r.Recorder)
	telemetry.ObserveReconcileStage(ctx, "handler_init", handlerInit)
	if err != nil {
		log.Error(err, "failed to initialize feature handler", "feature", featureName)
		telemetry.ObserveReconcileError(ctx, "handler_init")
		telemetry.ObserveReconcileResult(ctx, "error")
		return ctrl.Result{}, err
	}

	// feature reconcile
	featStart := time.Now()
	err = handler.Reconcile(ctx, ai)
	telemetry.ObserveReconcileStage(ctx, "feature_reconcile", featStart)
	if errors.Is(err, featurecommon.ErrRemovedByOwner) {
		// The owning platform dropped this feature or is gone (MPR-288). Pruning or
		// garbage collection removes the AIService; there is nothing to report.
		log.V(1).Info("owning AIPlatform no longer declares this feature; leaving removal to the platform", "feature", featureName)
		telemetry.ObserveReconcileResult(ctx, "success")
		return ctrl.Result{}, nil
	}
	if err != nil {
		if featureName == "agentruntime" && agentruntime.IsReconcileRetry(err) {
			// Job watches and AIService changes can wake the controller sooner.
			// The bounded retry also covers missed events and status-only races.
			return ctrl.Result{RequeueAfter: agentRuntimeRequeueDelay}, nil
		}
		log.Error(err, "feature reconciliation failed", "feature", featureName)
		telemetry.ObserveReconcileError(ctx, "reconcile")
		telemetry.ObserveReconcileResult(ctx, "error")
		return ctrl.Result{}, err
	}
	if featureName == "agentruntime" {
		// The feature owns and persists its conditions, including all error paths.
		// A second generic write would churn status or manufacture Ready=True.
		telemetry.SetObservedGeneration(ctx, ai.Status.ObservedGeneration)
		for _, c := range ai.Status.Conditions {
			if c.Type == "Ready" {
				telemetry.SetCondition(ctx, "Ready", string(c.Status))
			}
		}
		if !featurecommon.IsCurrentServiceReady(ai) {
			// Backend watches drive normal progress. This bounded fallback covers
			// missed observations and stops once the current generation is ready.
			return ctrl.Result{RequeueAfter: agentRuntimeRequeueDelay}, nil
		}
		telemetry.ObserveReconcileResult(ctx, "success")
		return ctrl.Result{}, nil
	}

	// status update
	if err := r.reconcileStatus(ctx, ai); err != nil {
		telemetry.ObserveReconcileError(ctx, "status_update")
		return ctrl.Result{}, err
	}

	telemetry.ObserveReconcileResult(ctx, "success")
	if featureName == "slim" && ai.Spec.SplunkConfiguration.CACertRef != nil {
		// Certificate expiry can invalidate trust without an event on the Secret.
		return ctrl.Result{RequeueAfter: time.Minute}, nil
	}
	return ctrl.Result{}, nil
}

// aiServiceEventFilter admits ordinary AIService changes. It also admits
// ConfigMap data changes in the global filter for values copied into pod templates.
func aiServiceEventFilter() predicate.Predicate {
	return predicate.Or(
		common.GenerationChangedPredicate(),
		common.AnnotationChangedPredicate(),
		common.LabelChangedPredicate(),
		common.ConfigMapChangedPredicate(),
		predicate.Funcs{
			CreateFunc:  func(event.CreateEvent) bool { return false },
			DeleteFunc:  func(event.DeleteEvent) bool { return false },
			GenericFunc: func(event.GenericEvent) bool { return false },
			UpdateFunc:  aiServiceRouteLifecycleChanged,
		},
	)
}

func aiServiceGlobalEventFilter() predicate.Predicate {
	// WithEventFilter is combined with each Owns predicate. Status-only updates
	// must pass both filters so schema completion, rollout progress and backend
	// health changes wake the AIService without waiting for a retry.
	return predicate.Or(
		aiServiceEventFilter(),
		referencedSecretChangedPredicate(),
		common.JobChangedPredicate(),
		common.DeploymentChangedPredicate(),
		runtimeBackendChangedPredicate(),
		agentRuntimeReadyChangedPredicate(),
	)
}

// SetupWithManager sets up the controller with the Manager.
func (r *AIServiceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	r.apiReader = mgr.GetAPIReader()
	// Register the reverse lookup before watches start using it to map events.
	if err := mgr.GetFieldIndexer().IndexField(context.Background(), &aiv1.AIService{}, runtimeWorkloadIndex, runtimeWorkloadKeys); err != nil {
		return err
	}
	if err := mgr.GetFieldIndexer().IndexField(context.Background(), &aiv1.AIService{}, runtimeRayPlatformIndex, runtimeRayPlatformKeys); err != nil {
		return err
	}
	return r.setupController(mgr)
}

func (r *AIServiceReconciler) setupController(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		// Runtime readiness wakes its SLIM sibling through the separate watch.
		// The primary watch ignores status-only writes to avoid self-triggering.
		For(&aiv1.AIService{}, builder.WithPredicates(aiServiceEventFilter())).
		Named("aiservice").
		// Owned resources with specific predicates to avoid reconciliation loops
		Owns(&corev1.ServiceAccount{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&corev1.ConfigMap{}, builder.WithPredicates(common.ConfigMapChangedPredicate())).
		Owns(&corev1.Secret{}, builder.WithPredicates(common.SecretChangedPredicate())).
		Owns(&certmanagerv1.Certificate{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&batchv1.Job{}, builder.WithPredicates(common.JobChangedPredicate())).
		Owns(&appsv1.Deployment{}, builder.WithPredicates(common.DeploymentChangedPredicate())).
		Owns(&autoscalingv2.HorizontalPodAutoscaler{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&policyv1.PodDisruptionBudget{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&networkingv1.NetworkPolicy{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&corev1.Service{}, builder.WithPredicates(predicate.Or(predicate.GenerationChangedPredicate{}, runtimeBackendChangedPredicate()))).
		Owns(&monitoringv1.ServiceMonitor{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		// These resources belong to Services, ReplicaSets or Deployments rather
		// than directly to the AIService; map their observations explicitly.
		Watches(&corev1.Service{}, handler.EnqueueRequestsFromMapFunc(r.findManagedRayConsumers), builder.WithPredicates(runtimeBackendChangedPredicate())).
		Watches(&discoveryv1.EndpointSlice{}, handler.EnqueueRequestsFromMapFunc(r.findRuntimeServicesForBackend), builder.WithPredicates(runtimeBackendChangedPredicate())).
		Watches(&corev1.Pod{}, handler.EnqueueRequestsFromMapFunc(r.findRuntimeServicesForBackend), builder.WithPredicates(runtimeBackendChangedPredicate())).
		Watches(&appsv1.ReplicaSet{}, handler.EnqueueRequestsFromMapFunc(r.findRuntimeServicesForBackend), builder.WithPredicates(runtimeBackendChangedPredicate())).
		Watches(&aiv1.AIService{}, handler.EnqueueRequestsFromMapFunc(r.findSlimSiblingsForRuntime), builder.WithPredicates(agentRuntimeReadyChangedPredicate())).
		// Watch referenced AIPlatform (not owned by AIService)
		Watches(
			&aiv1.AIPlatform{},
			handler.EnqueueRequestsFromMapFunc(r.findAIServicesForPlatform),
			builder.WithPredicates(predicate.Or(
				common.GenerationChangedPredicate(),
				common.AnnotationChangedPredicate(),
			)),
		).
		// Checkpoint credentials and SLIM issuer trust can reference user-owned
		// Secrets, so the owned-resource watch alone cannot pick up changes.
		Watches(
			&corev1.Secret{},
			handler.EnqueueRequestsFromMapFunc(r.findAIServicesForReferencedSecret),
			builder.WithPredicates(referencedSecretChangedPredicate()),
		).
		// Add predicates to filter events and avoid unnecessary reconciliations
		WithEventFilter(aiServiceGlobalEventFilter()).
		// Configure concurrency control
		WithOptions(controller.Options{
			MaxConcurrentReconciles: aiv1.TotalWorker,
		}).
		Complete(r)
}

// --- 8️⃣ reconcileStatus: update CR status/conditions ---
func (r *AIServiceReconciler) reconcileStatus(ctx context.Context, p *aiv1.AIService) error {
	// The runtime feature persists its health-based conditions on every path.
	// This generic object-reconciliation fallback must not replace that result.
	if p.Spec.Feature.Name == "agentruntime" {
		return nil
	}
	previousStatus := p.Status.DeepCopy()
	// reflect observedGeneration
	p.Status.ObservedGeneration = p.Generation

	// Note: Feature reconciler already sets detailed stage conditions in Status.Conditions
	// We only update the overall Ready condition here if not already set by feature reconciler
	hasReadyCondition := false
	for _, c := range p.Status.Conditions {
		if c.Type == "Ready" {
			hasReadyCondition = true
			break
		}
	}

	// Only add Ready condition if feature reconciler didn't already add it
	if !hasReadyCondition {
		cond := metav1.Condition{
			Type:               "Ready",
			Status:             metav1.ConditionTrue,
			Reason:             "Reconciled",
			Message:            "All resources are up-to-date",
			LastTransitionTime: metav1.Now(),
		}
		p.Status.Conditions = append(p.Status.Conditions, cond)
	}

	// telemetry: gauges for generation & condition
	telemetry.SetObservedGeneration(ctx, p.Status.ObservedGeneration)

	// Get the Ready condition status for telemetry
	for _, c := range p.Status.Conditions {
		if c.Type == "Ready" {
			telemetry.SetCondition(ctx, "Ready", string(c.Status))
			break
		}
	}

	// FIXME: add AIService scale fields, set them here:
	// telemetry.SetDesiredReplicas(ctx, p.Spec.Replicas)
	// telemetry.SetReadyReplicas(ctx, p.Status.ReadyReplicas)

	// Feature reconcilers may already have persisted the current conditions.
	if equality.Semantic.DeepEqual(previousStatus, &p.Status) {
		return nil
	}

	// telemetry: API latency/counter for status update
	apiStart := time.Now()
	err := r.Status().Update(ctx, p)
	telemetry.ObserveAPILatency(ctx, "status", "k8s_status_update", apiStart)
	if err != nil {
		telemetry.IncAPIRequest(ctx, "status", "k8s_status_update", "error")
		telemetry.ObserveReconcileError(ctx, "status_update")
		return err
	}
	telemetry.IncAPIRequest(ctx, "status", "k8s_status_update", "ok")
	return nil
}

// findAIServicesForPlatform maps an AIPlatform resource to AIServices that reference it
func (r *AIServiceReconciler) findAIServicesForPlatform(ctx context.Context, platform client.Object) []reconcile.Request {
	log := logf.FromContext(ctx)

	var services aiv1.AIServiceList
	if err := r.List(ctx, &services, client.InNamespace(platform.GetNamespace())); err != nil {
		log.Error(err, "failed to list AIServices for AIPlatform", "platform", platform.GetName())
		return nil
	}

	var requests []reconcile.Request
	for _, svc := range services.Items {
		// Check if this service references the platform
		if svc.Spec.AIPlatformRef.Name == platform.GetName() &&
			(svc.Spec.AIPlatformRef.Namespace == platform.GetNamespace() || svc.Spec.AIPlatformRef.Namespace == "") {
			requests = append(requests, reconcile.Request{
				NamespacedName: types.NamespacedName{
					Name:      svc.Name,
					Namespace: svc.Namespace,
				},
			})
			log.V(1).Info("queueing AIService for reconciliation due to AIPlatform change",
				"service", svc.Name,
				"platform", platform.GetName())
		}
	}

	return requests
}

// findAIServicesForReferencedSecret wakes same-namespace consumers of
// checkpoint credentials or SLIM issuer trust.
func (r *AIServiceReconciler) findAIServicesForReferencedSecret(ctx context.Context, secret client.Object) []reconcile.Request {
	log := logf.FromContext(ctx)
	var services aiv1.AIServiceList
	if err := r.List(ctx, &services, client.InNamespace(secret.GetNamespace())); err != nil {
		log.Error(err, "failed to list AIServices for referenced Secret", "secret", secret.GetName())
		return nil
	}

	requests := make([]reconcile.Request, 0)
	for i := range services.Items {
		svc := &services.Items[i]
		var reference string
		switch svc.Spec.Feature.Name {
		case "agentruntime":
			reference = svc.Spec.CheckpointDbSecretRef
		case "slim":
			if ca := svc.Spec.SplunkConfiguration.CACertRef; ca != nil {
				reference = ca.Name
			}
		}
		if reference != "" && reference == secret.GetName() {
			requests = append(requests, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(svc)})
		}
	}
	return requests
}

func referencedSecretChangedPredicate() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc: func(e event.CreateEvent) bool {
			_, ok := e.Object.(*corev1.Secret)
			return ok
		},
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldSecret, oldOK := e.ObjectOld.(*corev1.Secret)
			newSecret, newOK := e.ObjectNew.(*corev1.Secret)
			return oldOK && newOK && oldSecret.ResourceVersion != newSecret.ResourceVersion
		},
		DeleteFunc: func(e event.DeleteEvent) bool {
			_, ok := e.Object.(*corev1.Secret)
			return ok
		},
	}
}

func containsString(slice []string, s string) bool {
	for _, x := range slice {
		if x == s {
			return true
		}
	}
	return false
}

func removeString(slice []string, s string) []string {
	out := make([]string, 0, len(slice))
	for _, x := range slice {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}
