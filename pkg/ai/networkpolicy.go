package ai_platform

import (
	"context"
	"fmt"
	"os"
	"strings"

	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/splunk/splunk-ai-operator/pkg/ai/features/common"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"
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
// Scoped interfaces stay reachable: Ray Serve (8000) is the model-inference
// API used by SAIA, SLIM and the optional Ingress, and the metrics ports are
// read-only Prometheus endpoints.
const (
	// DisableNetworkPoliciesEnv turns the policies off (value "true"). The
	// operator then deletes the policies it created earlier.
	DisableNetworkPoliciesEnv = "DISABLE_AI_NETWORK_POLICIES"
	// KubeRayNamespaceEnv overrides the namespace of the KubeRay operator,
	// which must reach the Ray dashboard to manage the RayService.
	KubeRayNamespaceEnv     = "KUBERAY_OPERATOR_NAMESPACE"
	defaultKubeRayNamespace = "ray-system"
	// kubeRayOperatorPodName is the app.kubernetes.io/name label of the
	// KubeRay operator pod (upstream kuberay-operator Helm chart).
	kubeRayOperatorPodName = "kuberay-operator"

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

func networkPoliciesDisabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(DisableNetworkPoliciesEnv)), "true")
}

func kubeRayNamespace() string {
	if ns := strings.TrimSpace(os.Getenv(KubeRayNamespaceEnv)); ns != "" {
		return ns
	}
	return defaultKubeRayNamespace
}

func tcpPort(port int32) networkingv1.NetworkPolicyPort {
	proto := corev1.ProtocolTCP
	p := intstr.FromInt32(port)
	return networkingv1.NetworkPolicyPort{Protocol: &proto, Port: &p}
}

// buildRayNetworkPolicySpec returns the ingress rules for all Ray pods.
func buildRayNetworkPolicySpec(kubeRayNS string) networkingv1.NetworkPolicySpec {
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
				// through the dashboard API (GET /api/serve/applications/
				// every few seconds). No other pod may use port 8265.
				From: []networkingv1.NetworkPolicyPeer{{
					NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
						"kubernetes.io/metadata.name": kubeRayNS,
					}},
					PodSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
						"app.kubernetes.io/name": kubeRayOperatorPodName,
					}},
				}},
				Ports: []networkingv1.NetworkPolicyPort{tcpPort(rayDashboardPort)},
			},
			{
				// Scoped interfaces, open to any peer: Ray Serve (SAIA, SLIM,
				// Ingress controller) and the read-only metrics endpoints.
				Ports: []networkingv1.NetworkPolicyPort{
					tcpPort(rayServePort),
					tcpPort(rayMetricsPort),
					tcpPort(rayASMetricsPort),
					tcpPort(rayDashMetricPort),
				},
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
	logger := log.FromContext(ctx)
	policies := map[string]networkingv1.NetworkPolicySpec{
		rayNetworkPolicyName(p):      buildRayNetworkPolicySpec(kubeRayNamespace()),
		weaviateNetworkPolicyName(p): buildWeaviateNetworkPolicySpec(p),
	}

	if networkPoliciesDisabled() {
		for name := range policies {
			np := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: p.Namespace}}
			if err := r.Client.Delete(ctx, np); err != nil && !apierrors.IsNotFound(err) {
				return fmt.Errorf("delete NetworkPolicy %s: %w", name, err)
			}
		}
		logger.Info("AI Pod NetworkPolicies are disabled", "env", DisableNetworkPoliciesEnv)
		return nil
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
	}
	return nil
}
