package ai_platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"

	rayv1 "github.com/ray-project/kuberay/ray-operator/apis/ray/v1"
	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/splunk/splunk-ai-operator/pkg/ai/features/common"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

// NetworkPolicies for the AIPlatform's trusted-access endpoints (PSB
// SEC-CSP-LOGTRUST, CCF-18235).
//
// The Ray dashboard / Jobs API (8265), the Ray client server (10001), the GCS
// (6379) and the other Ray-internal ports allow arbitrary code execution on
// the Ray cluster, and Weaviate allows unrestricted read/write of all vectors.
// Neither authenticates callers in the on-premises offering, and neither logs
// who used it. These policies remove direct network access from other pods,
// so the only way for a person to reach these endpoints is `oc port-forward` or
// `oc exec`, which the Kubernetes API server audit log records with the user.
//
// Ray Serve (8000) has no authentication either, so only its callers can reach
// it (CCF-18273, CCF-18209). The read-only metrics ports stay open.
const (
	// KubeRay reaches the Ray dashboard to manage the RayService and Ray Serve
	// to check the proxy. The cluster-setup installers put KubeRay in ray-system.
	// The Helm chart installs it in the release namespace and sets kubeRayNamespaceEnv.
	defaultKubeRayNamespace = "ray-system"
	kubeRayNamespaceEnv     = "KUBERAY_OPERATOR_NAMESPACE"
	// kubeRayOperatorPodName is the app.kubernetes.io/name label of the
	// KubeRay operator pod (upstream kuberay-operator Helm chart).
	kubeRayOperatorPodName = "kuberay-operator"

	// Namespace of a non-OpenShift Ingress controller (Helm: ingressControllerNamespace).
	ingressControllerNamespaceEnv = "INGRESS_CONTROLLER_NAMESPACE"
	// Namespace label of the OpenShift router.
	openShiftIngressPolicyGroupLabel = "policy-group.network.openshift.io/ingress"
	rayClusterLabel                  = "ray.io/cluster"

	rayServePort      = 8000
	rayDashboardPort  = 8265
	rayMetricsPort    = 8080
	rayASMetricsPort  = 44217
	rayDashMetricPort = 44227
	weaviateHTTPPort  = 8080
	weaviateGRPCPort  = 50051
)

// rayNodeLabels select every Ray head and worker pod that KubeRay creates in
// the namespace. KubeRay's own labels are used (not a label in the RayService
// pod template) so that the policy also covers the new RayCluster during a
// zero-downtime upgrade, and so that this change does not roll the Ray pods.
var rayNodeLabels = map[string]string{
	"ray.io/is-ray-node":           "yes",
	"app.kubernetes.io/created-by": "kuberay-operator",
}

var errNetworkPolicyOwnerConflict = errors.New("NetworkPolicy has a different owner")

func rayNetworkPolicyName(p *aiApi.AIPlatform) string {
	return p.Name + "-ray-trusted-access"
}

func rayServeIngressPolicyName(p *aiApi.AIPlatform) string {
	return p.Name + "-ray-serve-ingress"
}

func weaviateNetworkPolicyName(p *aiApi.AIPlatform) string {
	return p.Name + "-weaviate-trusted-access"
}

// kubeRayNamespace returns the namespace of the KubeRay operator.
func kubeRayNamespace() string {
	if ns := os.Getenv(kubeRayNamespaceEnv); ns != "" {
		return ns
	}
	return defaultKubeRayNamespace
}

func tcpPort(port int32) networkingv1.NetworkPolicyPort {
	proto := corev1.ProtocolTCP
	p := intstr.FromInt32(port)
	return networkingv1.NetworkPolicyPort{Protocol: &proto, Port: &p}
}

// kubeRayOperatorPeer selects the KubeRay operator pod.
func kubeRayOperatorPeer() networkingv1.NetworkPolicyPeer {
	return networkingv1.NetworkPolicyPeer{
		NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
			"kubernetes.io/metadata.name": kubeRayNamespace(),
		}},
		PodSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
			"app.kubernetes.io/name": kubeRayOperatorPodName,
		}},
	}
}

func ingressEnabled(p *aiApi.AIPlatform) bool {
	return p.Spec.Ingress != nil && p.Spec.Ingress.Enabled
}

func rayServeIngressPeers() []networkingv1.NetworkPolicyPeer {
	peers := []networkingv1.NetworkPolicyPeer{{
		NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
			openShiftIngressPolicyGroupLabel: "",
		}},
	}}
	if ns := os.Getenv(ingressControllerNamespaceEnv); ns != "" {
		peers = append(peers, networkingv1.NetworkPolicyPeer{
			NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
				"kubernetes.io/metadata.name": ns,
			}},
		})
	}
	return peers
}

// buildRayNetworkPolicySpec returns the ingress rules for all Ray pods.
func buildRayNetworkPolicySpec() networkingv1.NetworkPolicySpec {
	return networkingv1.NetworkPolicySpec{
		PodSelector: metav1.LabelSelector{MatchLabels: rayNodeLabels},
		PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
		Ingress: []networkingv1.NetworkPolicyIngressRule{
			{
				// Ray head <-> workers: GCS, raylet, object manager, dashboard
				// agent and worker ports. Ray uses many dynamic ports, so all
				// ports are open between Ray pods.
				From: []networkingv1.NetworkPolicyPeer{{
					PodSelector: &metav1.LabelSelector{MatchLabels: rayNodeLabels},
				}},
			},
			{
				// The KubeRay operator reads and updates Serve applications
				// through the dashboard API. The Ray-to-Ray rule also admits this port.
				From:  []networkingv1.NetworkPolicyPeer{kubeRayOperatorPeer()},
				Ports: []networkingv1.NetworkPolicyPort{tcpPort(rayDashboardPort)},
			},
			{
				// The read-only metrics endpoints stay open to any peer.
				Ports: []networkingv1.NetworkPolicyPort{
					tcpPort(rayMetricsPort),
					tcpPort(rayASMetricsPort),
					tcpPort(rayDashMetricPort),
				},
			},
			{
				// Ray Serve: local callers and the KubeRay proxy health check.
				From:  []networkingv1.NetworkPolicyPeer{{PodSelector: &metav1.LabelSelector{}}, kubeRayOperatorPeer()},
				Ports: []networkingv1.NetworkPolicyPort{tcpPort(rayServePort)},
			},
		},
	}
}

func buildRayServeIngressPolicySpec(clusters []string) networkingv1.NetworkPolicySpec {
	return networkingv1.NetworkPolicySpec{
		PodSelector: metav1.LabelSelector{
			MatchLabels: rayNodeLabels,
			MatchExpressions: []metav1.LabelSelectorRequirement{{
				Key: rayClusterLabel, Operator: metav1.LabelSelectorOpIn, Values: clusters,
			}},
		},
		PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
		Ingress: []networkingv1.NetworkPolicyIngressRule{{
			From:  rayServeIngressPeers(),
			Ports: []networkingv1.NetworkPolicyPort{tcpPort(rayServePort)},
		}},
	}
}

func rayServiceBelongsToPlatform(service *rayv1.RayService, p *aiApi.AIPlatform) bool {
	for _, ref := range service.OwnerReferences {
		if ref.APIVersion == aiApi.GroupVersion.String() && ref.Kind == "AIPlatform" &&
			ref.Name == p.Name && p.UID != "" && ref.UID == p.UID {
			return service.UID != ""
		}
	}
	return false
}

func rayObjectControlledBy(object, owner client.Object, kind string) bool {
	ref := metav1.GetControllerOf(object)
	return owner.GetUID() != "" && ref != nil && ref.APIVersion == rayv1.GroupVersion.String() &&
		ref.Kind == kind && ref.Name == owner.GetName() && ref.UID == owner.GetUID()
}

// rayServeIngressClusters includes replacements as soon as KubeRay creates them.
// KubeRay keeps the previous cluster around briefly after switching its Services.
func (r *AIPlatformReconciler) rayServeIngressClusters(ctx context.Context, p *aiApi.AIPlatform) ([]string, error) {
	var service rayv1.RayService
	if err := r.Get(ctx, client.ObjectKeyFromObject(p), &service); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	if !service.DeletionTimestamp.IsZero() || !rayServiceBelongsToPlatform(&service, p) {
		return nil, nil
	}

	var clusters rayv1.RayClusterList
	if err := r.List(ctx, &clusters, client.InNamespace(p.Namespace)); err != nil {
		return nil, err
	}
	targets := make(map[string]*rayv1.RayCluster)
	for i := range clusters.Items {
		cluster := &clusters.Items[i]
		if cluster.UID != "" && cluster.DeletionTimestamp.IsZero() && rayObjectControlledBy(cluster, &service, "RayService") {
			targets[cluster.Name] = cluster
		}
	}
	if len(targets) == 0 {
		return nil, nil
	}

	// KubeRay preserves labels already present on templates. A legacy template
	// can therefore assign pods to a different cluster's selector.
	conflicts := make(map[string]string)
	for i := range clusters.Items {
		cluster := &clusters.Items[i]
		if !cluster.DeletionTimestamp.IsZero() {
			continue
		}
		check := func(labels map[string]string) {
			if claim := labels[rayClusterLabel]; claim != cluster.Name && targets[claim] != nil {
				conflicts[claim] = fmt.Sprintf("RayCluster %s template claims its cluster label", cluster.Name)
			}
		}
		check(cluster.Spec.HeadGroupSpec.Template.Labels)
		for _, group := range cluster.Spec.WorkerGroupSpecs {
			check(group.Template.Labels)
		}
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(p.Namespace), client.MatchingLabels(rayNodeLabels)); err != nil {
		return nil, err
	}
	for i := range pods.Items {
		pod := &pods.Items[i]
		name := pod.Labels[rayClusterLabel]
		if target := targets[name]; target != nil && !rayObjectControlledBy(pod, target, "RayCluster") {
			conflicts[name] = fmt.Sprintf("Pod %s claims its cluster label without the matching controller", pod.Name)
		}
	}

	names := make([]string, 0, len(targets))
	for name := range targets {
		if conflict, found := conflicts[name]; found {
			r.Recorder.Eventf(p, corev1.EventTypeWarning, "RayServeIngressLabelConflict",
				"Withholding Ray Serve ingress for RayCluster %s: %s", name, conflict)
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// buildWeaviateNetworkPolicySpec returns the ingress rules for Weaviate.
func buildWeaviateNetworkPolicySpec(p *aiApi.AIPlatform) networkingv1.NetworkPolicySpec {
	return networkingv1.NetworkPolicySpec{
		PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{
			"app": p.Name + "-weaviate",
		}},
		PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
		Ingress: []networkingv1.NetworkPolicyIngressRule{{
			From: []networkingv1.NetworkPolicyPeer{{
				PodSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
					common.VectorDBClientLabel: "true",
				}},
			}},
			Ports: []networkingv1.NetworkPolicyPort{
				tcpPort(weaviateHTTPPort),
				tcpPort(weaviateGRPCPort),
			},
		}},
	}
}

// ReconcileNetworkPolicies creates or updates the NetworkPolicies that limit
// network access to the Ray and Weaviate trusted-access endpoints.
func (r *AIPlatformReconciler) ReconcileNetworkPolicies(ctx context.Context, p *aiApi.AIPlatform) error {
	// Install the narrower allowance before updating a legacy broad policy.
	// On a transient failure leave the existing policies in place and retry.
	ingressErr := r.reconcileRayServeIngressPolicy(ctx, p)
	if ingressErr != nil {
		r.Recorder.Eventf(p, corev1.EventTypeWarning, "NetworkPolicyFailed",
			"Failed to reconcile NetworkPolicy %s: %v", rayServeIngressPolicyName(p), ingressErr)
		// A caller-owned policy can occupy the companion name indefinitely.
		// Remove our broad allowance even when we cannot install its replacement.
		if !errors.Is(ingressErr, errNetworkPolicyOwnerConflict) {
			return ingressErr
		}
	}
	for _, policy := range []struct {
		name string
		spec networkingv1.NetworkPolicySpec
	}{
		{rayNetworkPolicyName(p), buildRayNetworkPolicySpec()},
		{weaviateNetworkPolicyName(p), buildWeaviateNetworkPolicySpec(p)},
	} {
		_, err := r.upsertNetworkPolicy(ctx, p, policy.name, policy.spec)
		if err != nil {
			r.Recorder.Eventf(p, corev1.EventTypeWarning, "NetworkPolicyFailed",
				"Failed to create/update NetworkPolicy %s: %v", policy.name, err)
			return err
		}
	}
	return ingressErr
}

func (r *AIPlatformReconciler) reconcileRayServeIngressPolicy(ctx context.Context, p *aiApi.AIPlatform) error {
	name := rayServeIngressPolicyName(p)
	if ingressEnabled(p) {
		targets, err := r.rayServeIngressClusters(ctx, p)
		if err != nil {
			return fmt.Errorf("resolve Ray Serve ingress targets for %s: %w", p.Name, err)
		}
		if len(targets) != 0 {
			op, err := r.upsertNetworkPolicy(ctx, p, name, buildRayServeIngressPolicySpec(targets))
			if err == nil && op != controllerutil.OperationResultNone && os.Getenv(ingressControllerNamespaceEnv) == "" {
				r.Recorder.Eventf(p, corev1.EventTypeWarning, "IngressControllerNamespaceNotSet",
					"spec.ingress is enabled but %s is not set. Only the OpenShift router is added as an Ingress peer for Ray Serve (port %d)",
					ingressControllerNamespaceEnv, rayServePort)
			}
			return err
		}
	}
	var policy networkingv1.NetworkPolicy
	if err := r.Get(ctx, client.ObjectKey{Namespace: p.Namespace, Name: name}, &policy); err != nil {
		return client.IgnoreNotFound(err)
	}
	if !metav1.IsControlledBy(&policy, p) {
		return nil
	}
	return client.IgnoreNotFound(r.Delete(ctx, &policy, client.Preconditions{
		UID: &policy.UID, ResourceVersion: &policy.ResourceVersion,
	}))
}

func (r *AIPlatformReconciler) upsertNetworkPolicy(ctx context.Context, p *aiApi.AIPlatform, name string, spec networkingv1.NetworkPolicySpec) (controllerutil.OperationResult, error) {
	np := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: p.Namespace}}
	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, np, func() error {
		if np.ResourceVersion != "" && !metav1.IsControlledBy(np, p) {
			return fmt.Errorf("%w: expected AIPlatform %s", errNetworkPolicyOwnerConflict, p.Name)
		}
		if np.Labels == nil {
			np.Labels = map[string]string{}
		}
		np.Labels["app.kubernetes.io/managed-by"] = "splunk-ai-operator"
		np.Labels["app.kubernetes.io/part-of"] = p.Name
		np.Spec = spec
		return controllerutil.SetControllerReference(p, np, r.Scheme)
	})
	if err != nil {
		return op, fmt.Errorf("create/update NetworkPolicy %s: %w", name, err)
	}
	if op == controllerutil.OperationResultCreated {
		r.Recorder.Eventf(p, corev1.EventTypeNormal, "NetworkPolicyCreated", "Created NetworkPolicy %s", name)
	}
	return op, nil
}
