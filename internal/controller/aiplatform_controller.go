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
	"maps"
	"reflect"
	"slices"
	"time"

	rayv1 "github.com/ray-project/kuberay/ray-operator/apis/ray/v1"
	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/splunk/splunk-ai-operator/internal/controller/common"
	telemetry "github.com/splunk/splunk-ai-operator/internal/telemetry"
	aiplatform "github.com/splunk/splunk-ai-operator/pkg/ai"
	"github.com/splunk/splunk-ai-operator/pkg/config"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

const ownerKey = ".metadata.controller"
const aiPlatformFinalizer = "ai.splunk.com/aiplatform-protect"
const rayClusterPodLabel = "ray.io/cluster"

// +kubebuilder:rbac:groups=ai.splunk.com,resources=aiplatforms,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ai.splunk.com,resources=aiplatforms/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=ai.splunk.com,resources=aiplatforms/finalizers,verbs=update
// +kubebuilder:rbac:groups=ai.splunk.com,resources=aiservices,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cert-manager.io,resources=certificates,verbs=get;list;watch
// +kubebuilder:rbac:groups=opentelemetry.io,resources=opentelemetrycollectors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=servicemonitors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=prometheusrules,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=podmonitors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ray.io,resources=rayservices,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ray.io,resources=rayclusters,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ray.io,resources=rayjobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=statefulsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=endpoints,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=serviceaccounts,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=roles,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=rolebindings,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=ingresses,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update;patch;delete
// Events go to the CR's namespace; the recorder writes core v1 Events.
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// AIPlatformReconciler reconciles a AIPlatform
type AIPlatformReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
	Config   *config.OperatorConfig // injected runtime config
}

func (r *AIPlatformReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	// telemetry setup omitted for brevity

	// fetch
	p := &aiv1.AIPlatform{}
	if err := r.Get(ctx, req.NamespacedName, p); err != nil {
		if client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	// deletion flow
	if p.DeletionTimestamp != nil {
		// only act if our finalizer is present
		if containsString(p.Finalizers, aiPlatformFinalizer) {
			// 1) run cleanup for platform‑level resources
			// delete or detach external resources here
			// example: ensure Ray and Weaviate are removed
			if done, err := r.finalizePlatform(ctx, p); err != nil {
				// transient error, requeue
				return ctrl.Result{}, err
			} else if !done {
				// still waiting on children to disappear, requeue soon
				return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
			}

			// 2) remove finalizer, allow deletion to complete
			p.Finalizers = removeString(p.Finalizers, aiPlatformFinalizer)
			if err := r.Update(ctx, p); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	// normal reconcile
	svc := aiplatform.New(p, r.Client, r.Scheme, r.Recorder)
	res, err := svc.Reconcile(ctx, p)

	// optional: update platform status summary here
	// _ = r.reconcileStatus(ctx, p)

	return res, err
}

// --- 8️⃣ reconcileStatus: update CR status/conditions ---
func (r *AIPlatformReconciler) reconcileStatus(ctx context.Context, p *aiv1.AIPlatform) error {
	// reflect observedGeneration
	p.Status.ObservedGeneration = p.Generation

	cond := metav1.Condition{
		Type:               "Ready",
		Status:             metav1.ConditionTrue,
		Reason:             "Reconciled",
		Message:            "All resources are up-to-date",
		LastTransitionTime: metav1.Now(),
	}
	p.Status.Conditions = []metav1.Condition{cond}

	// ----- telemetry: gauges for generation & condition -----
	telemetry.SetObservedGeneration(ctx, p.Status.ObservedGeneration)
	telemetry.SetCondition(ctx, "Ready", string(cond.Status))

	// ----- telemetry: API latency/counter for status update (optional but useful) -----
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

// SetupWithManager sets up the controller with the Manager.
func (r *AIPlatformReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// 1) Field index so we can quickly list AIService children by owning AIPlatform
	if err := mgr.GetFieldIndexer().IndexField(
		context.Background(),
		&aiv1.AIService{},
		ownerKey, // ".metadata.controller"
		func(rawObj client.Object) []string {
			svc := rawObj.(*aiv1.AIService)
			owner := metav1.GetControllerOf(svc)
			if owner == nil {
				return nil
			}
			if owner.APIVersion != aiv1.GroupVersion.String() || owner.Kind != "AIPlatform" {
				return nil
			}
			return []string{owner.Name}
		},
	); err != nil {
		return err
	}

	b := ctrl.NewControllerManagedBy(mgr).
		Named("aiplatform").
		For(&aiv1.AIPlatform{}).
		// AIPlatform owns its AIService children - reconcile on generation changes
		Owns(&aiv1.AIService{}, builder.WithPredicates(predicate.Or(
			common.GenerationChangedPredicate(),
			common.AnnotationChangedPredicate(),
		))).
		// A RayService has a non-controller AIPlatform reference, and its RayClusters
		// are grandchildren. Map their lifecycle events through verified owners.
		Watches(&rayv1.RayService{}, handler.EnqueueRequestsFromMapFunc(r.platformForRayService),
			builder.WithPredicates(rayServiceWatchPredicate())).
		Watches(&rayv1.RayCluster{}, handler.EnqueueRequestsFromMapFunc(r.platformsForRayCluster),
			builder.WithPredicates(rayClusterWatchPredicate())).
		Watches(&corev1.Pod{}, handler.EnqueueRequestsFromMapFunc(r.platformForRayPod),
			builder.WithPredicates(rayPodWatchPredicate())).
		// Weaviate pieces - whatever we create at the platform level
		Owns(&appsv1.StatefulSet{}, builder.WithPredicates(common.StatefulSetChangedPredicate())). // if platform creates Weaviate as a StatefulSet
		Owns(&appsv1.Deployment{}, builder.WithPredicates(common.DeploymentChangedPredicate())).   // or a Deployment, if that's how we run it
		Owns(&corev1.Service{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&corev1.ServiceAccount{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})). // for Weaviate service account
		Owns(&corev1.ConfigMap{}, builder.WithPredicates(common.ConfigMapChangedPredicate())).
		Owns(&corev1.Secret{}, builder.WithPredicates(common.SecretChangedPredicate())).
		// RBAC resources for Ray autoscaler
		Owns(&rbacv1.Role{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&rbacv1.RoleBinding{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		// Trusted-access NetworkPolicies for Ray and Weaviate (CCF-18235)
		Owns(&networkingv1.NetworkPolicy{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		// Preserve the existing filter for the platform and direct children.
		// The Ray watches apply their own filters for metadata and template changes.
		WithEventFilter(predicate.Or(
			predicate.NewPredicateFuncs(func(obj client.Object) bool {
				switch obj.(type) {
				case *rayv1.RayService, *rayv1.RayCluster, *corev1.Pod:
					return true
				default:
					return false
				}
			}),
			common.GenerationChangedPredicate(),
			common.AnnotationChangedPredicate(),
			common.LabelChangedPredicate(),
		)).
		WithOptions(controller.Options{
			MaxConcurrentReconciles: aiv1.TotalWorker,
		})

	return b.Complete(r)
}

func refsMatchGroup(ref metav1.OwnerReference, group, kind string) bool {
	version, err := schema.ParseGroupVersion(ref.APIVersion)
	return err == nil && version.Group == group && ref.Kind == kind && ref.Name != "" && ref.UID != ""
}

func (r *AIPlatformReconciler) platformForRayService(ctx context.Context, obj client.Object) []ctrl.Request {
	for _, ref := range obj.GetOwnerReferences() {
		if !refsMatchGroup(ref, aiv1.GroupVersion.Group, "AIPlatform") || ref.Name != obj.GetName() {
			continue
		}
		key := client.ObjectKey{Namespace: obj.GetNamespace(), Name: ref.Name}
		platform := &aiv1.AIPlatform{}
		if err := r.Get(ctx, key, platform); err == nil && platform.UID == ref.UID {
			return []ctrl.Request{{NamespacedName: key}}
		}
	}
	return nil
}

func (r *AIPlatformReconciler) platformForOwnedRayCluster(ctx context.Context, cluster *rayv1.RayCluster) []ctrl.Request {
	ref := metav1.GetControllerOf(cluster)
	if ref == nil || !refsMatchGroup(*ref, rayv1.GroupVersion.Group, "RayService") {
		return nil
	}
	service := &rayv1.RayService{}
	key := client.ObjectKey{Namespace: cluster.Namespace, Name: ref.Name}
	if err := r.Get(ctx, key, service); err != nil || service.UID != ref.UID {
		return nil
	}
	return r.platformForRayService(ctx, service)
}

func (r *AIPlatformReconciler) platformForClusterLabel(ctx context.Context, namespace, clusterName string) []ctrl.Request {
	cluster := &rayv1.RayCluster{}
	key := client.ObjectKey{Namespace: namespace, Name: clusterName}
	if err := r.Get(ctx, key, cluster); err != nil {
		return nil
	}
	return r.platformForOwnedRayCluster(ctx, cluster)
}

func rayClusterLabelClaims(cluster *rayv1.RayCluster) []string {
	claims := make(map[string]struct{})
	add := func(labels map[string]string) {
		if name := labels[rayClusterPodLabel]; name != "" && name != cluster.Name {
			claims[name] = struct{}{}
		}
	}
	add(cluster.Spec.HeadGroupSpec.Template.Labels)
	for _, worker := range cluster.Spec.WorkerGroupSpecs {
		add(worker.Template.Labels)
	}
	return slices.Sorted(maps.Keys(claims))
}

func (r *AIPlatformReconciler) platformsForRayCluster(ctx context.Context, obj client.Object) []ctrl.Request {
	cluster := obj.(*rayv1.RayCluster)
	requests := r.platformForOwnedRayCluster(ctx, cluster)
	// A legacy template can claim another cluster's label, changing that
	// platform's policy even when the legacy cluster has a different owner.
	for _, name := range rayClusterLabelClaims(cluster) {
		requests = append(requests, r.platformForClusterLabel(ctx, cluster.Namespace, name)...)
	}
	return requests
}

func rayPodClusterClaim(obj client.Object) string {
	labels := obj.GetLabels()
	if labels["ray.io/is-ray-node"] != "yes" || labels["app.kubernetes.io/created-by"] != "kuberay-operator" {
		return ""
	}
	return labels[rayClusterPodLabel]
}

func (r *AIPlatformReconciler) platformForRayPod(ctx context.Context, obj client.Object) []ctrl.Request {
	if name := rayPodClusterClaim(obj); name != "" {
		// Resolve the claim even if the Pod has a different controller owner.
		return r.platformForClusterLabel(ctx, obj.GetNamespace(), name)
	}
	return nil
}

func rayWatchIdentityChanged(e event.UpdateEvent) bool {
	return e.ObjectOld.GetUID() != e.ObjectNew.GetUID() ||
		!reflect.DeepEqual(e.ObjectOld.GetOwnerReferences(), e.ObjectNew.GetOwnerReferences()) ||
		(e.ObjectOld.GetDeletionTimestamp() == nil) != (e.ObjectNew.GetDeletionTimestamp() == nil)
}

func rayServiceWatchPredicate() predicate.Predicate {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			return rayWatchIdentityChanged(e) || e.ObjectOld.GetGeneration() != e.ObjectNew.GetGeneration()
		},
	}
}

func rayClusterWatchPredicate() predicate.Predicate {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			return rayWatchIdentityChanged(e) || !slices.Equal(
				rayClusterLabelClaims(e.ObjectOld.(*rayv1.RayCluster)),
				rayClusterLabelClaims(e.ObjectNew.(*rayv1.RayCluster)),
			)
		},
	}
}

func rayPodWatchPredicate() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc: func(e event.CreateEvent) bool { return rayPodClusterClaim(e.Object) != "" },
		DeleteFunc: func(e event.DeleteEvent) bool { return rayPodClusterClaim(e.Object) != "" },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldClaim, newClaim := rayPodClusterClaim(e.ObjectOld), rayPodClusterClaim(e.ObjectNew)
			return oldClaim != newClaim || (newClaim != "" && rayWatchIdentityChanged(e))
		},
	}
}

// finalizePlatform deletes platform‑owned children and waits until they are gone.
// Return (true, nil) when it is safe to remove the finalizer.
func (r *AIPlatformReconciler) finalizePlatform(ctx context.Context, p *aiv1.AIPlatform) (bool, error) {
	// delete AIService children, they may in turn delete lower layers they own
	{
		var services aiv1.AIServiceList
		if err := r.List(ctx, &services,
			client.InNamespace(p.Namespace),
			client.MatchingFields{ownerKey: p.Name},
		); err != nil {
			return false, err
		}
		for i := range services.Items {
			svc := &services.Items[i]
			// best effort delete
			_ = r.Delete(ctx, svc)
		}
		if len(services.Items) > 0 {
			return false, nil // wait for GC
		}
	}

	return true, nil
}
