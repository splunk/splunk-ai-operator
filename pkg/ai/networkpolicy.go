package ai_platform

import (
	"context"
	"fmt"
	"os"

	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/splunk/splunk-ai-operator/pkg/ai/features/common"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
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

func rayNetworkPolicyName(p *aiApi.AIPlatform) string {
	return p.Name + "-ray-trusted-access"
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

// rayServePeers admits pods in the AIPlatform namespace and the KubeRay
// operator, which checks :8000/-/healthz. When ingress is enabled, the policy
// also admits the OpenShift router and any configured Ingress controller namespace.
func rayServePeers(p *aiApi.AIPlatform) []networkingv1.NetworkPolicyPeer {
	peers := []networkingv1.NetworkPolicyPeer{
		{PodSelector: &metav1.LabelSelector{}},
		kubeRayOperatorPeer(),
	}
	if !ingressEnabled(p) {
		return peers
	}
	peers = append(peers, networkingv1.NetworkPolicyPeer{
		NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
			openShiftIngressPolicyGroupLabel: "",
		}},
	})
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
func buildRayNetworkPolicySpec(p *aiApi.AIPlatform) networkingv1.NetworkPolicySpec {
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
				// Ray Serve: only its callers (see rayServePeers).
				From:  rayServePeers(p),
				Ports: []networkingv1.NetworkPolicyPort{tcpPort(rayServePort)},
			},
		},
	}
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
	policies := map[string]networkingv1.NetworkPolicySpec{
		rayNetworkPolicyName(p):      buildRayNetworkPolicySpec(p),
		weaviateNetworkPolicyName(p): buildWeaviateNetworkPolicySpec(p),
	}

	for name, spec := range policies {
		np := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: p.Namespace}}
		desired := spec
		op, err := controllerutil.CreateOrUpdate(ctx, r.Client, np, func() error {
			if np.Labels == nil {
				np.Labels = map[string]string{}
			}
			np.Labels["app.kubernetes.io/managed-by"] = "splunk-ai-operator"
			np.Labels["app.kubernetes.io/part-of"] = p.Name
			np.Spec = desired
			return controllerutil.SetControllerReference(p, np, r.Scheme)
		})
		if err != nil {
			r.Recorder.Eventf(p, corev1.EventTypeWarning, "NetworkPolicyFailed",
				"Failed to create/update NetworkPolicy %s: %v", name, err)
			return fmt.Errorf("create/update NetworkPolicy %s: %w", name, err)
		}
		if op == controllerutil.OperationResultCreated {
			r.Recorder.Eventf(p, corev1.EventTypeNormal, "NetworkPolicyCreated", "Created NetworkPolicy %s", name)
		}
		if name == rayNetworkPolicyName(p) && op != controllerutil.OperationResultNone &&
			ingressEnabled(p) && os.Getenv(ingressControllerNamespaceEnv) == "" {
			r.Recorder.Eventf(p, corev1.EventTypeWarning, "IngressControllerNamespaceNotSet",
				"spec.ingress is enabled but %s is not set. Only the OpenShift router is added as an Ingress peer for Ray Serve (port %d)",
				ingressControllerNamespaceEnv, rayServePort)
		}
	}
	return nil
}
