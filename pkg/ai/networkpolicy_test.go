package ai_platform

import (
	"context"
	"strings"
	"testing"

	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/splunk/splunk-ai-operator/pkg/ai/features/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func newNetworkPolicyTestPlatform() *aiApi.AIPlatform {
	return &aiApi.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-platform",
			Namespace: "ai-pod",
			UID:       types.UID("test-uid"),
		},
	}
}

func newNetworkPolicyTestReconciler(t *testing.T, p *aiApi.AIPlatform) *AIPlatformReconciler {
	t.Helper()
	s := setupSchemeForTestsWithIngress()
	fc := fake.NewClientBuilder().WithScheme(s).WithObjects(p).Build()
	return &AIPlatformReconciler{Client: fc, Scheme: s, Recorder: record.NewFakeRecorder(10)}
}

func getNetworkPolicy(t *testing.T, r *AIPlatformReconciler, name string) *networkingv1.NetworkPolicy {
	t.Helper()
	np := &networkingv1.NetworkPolicy{}
	require.NoError(t, r.Get(context.Background(), types.NamespacedName{Namespace: "ai-pod", Name: name}, np))
	return np
}

func portNumbers(ports []networkingv1.NetworkPolicyPort) []int32 {
	out := make([]int32, 0, len(ports))
	for _, p := range ports {
		out = append(out, p.Port.IntVal)
	}
	return out
}

func TestReconcileNetworkPolicies_RayPolicy(t *testing.T) {
	t.Setenv(kubeRayNamespaceEnv, "") // default: cluster-setup installers
	p := newNetworkPolicyTestPlatform()
	r := newNetworkPolicyTestReconciler(t, p)

	require.NoError(t, r.ReconcileNetworkPolicies(context.Background(), p))

	np := getNetworkPolicy(t, r, "test-platform-ray-trusted-access")
	assert.Equal(t, map[string]string{
		"ray.io/is-ray-node":           "yes",
		"app.kubernetes.io/created-by": "kuberay-operator",
	}, np.Spec.PodSelector.MatchLabels, "must select every KubeRay head and worker pod")
	assert.Equal(t, []networkingv1.PolicyType{networkingv1.PolicyTypeIngress}, np.Spec.PolicyTypes)
	require.Len(t, np.Spec.Ingress, 4)

	// Rule 1: Ray pods talk to each other on all ports.
	intra := np.Spec.Ingress[0]
	assert.Empty(t, intra.Ports)
	require.Len(t, intra.From, 1)
	assert.Equal(t, np.Spec.PodSelector.MatchLabels, intra.From[0].PodSelector.MatchLabels)
	assert.Nil(t, intra.From[0].NamespaceSelector, "intra-cluster rule must stay in the namespace")

	// Rule 2: only the KubeRay operator may use the dashboard API.
	dash := np.Spec.Ingress[1]
	assert.Equal(t, []int32{8265}, portNumbers(dash.Ports))
	require.Len(t, dash.From, 1)
	assert.Equal(t, map[string]string{"kubernetes.io/metadata.name": "ray-system"},
		dash.From[0].NamespaceSelector.MatchLabels)
	assert.Equal(t, map[string]string{"app.kubernetes.io/name": "kuberay-operator"}, dash.From[0].PodSelector.MatchLabels)

	// Rule 3: only the read-only metrics ports are open to every peer.
	open := np.Spec.Ingress[2]
	assert.Empty(t, open.From)
	assert.ElementsMatch(t, []int32{8080, 44217, 44227}, portNumbers(open.Ports))
	for _, port := range open.Ports {
		assert.NotContains(t, []int32{8000, 8265, 10001, 6379, 52365}, port.Port.IntVal,
			"port %d must not be open to every peer", port.Port.IntVal)
	}

	// Rule 4: Ray Serve admits only pods in the AIPlatform namespace and the
	// KubeRay operator, which health-checks the head pod's Serve proxy.
	serve := np.Spec.Ingress[3]
	assert.Equal(t, []int32{8000}, portNumbers(serve.Ports))
	require.Len(t, serve.From, 2, "no Ingress controller peer while spec.ingress is off")
	require.NotNil(t, serve.From[0].PodSelector)
	assert.Empty(t, serve.From[0].PodSelector.MatchLabels, "every pod ...")
	assert.Nil(t, serve.From[0].NamespaceSelector, "... in the AIPlatform namespace only")
	assert.Equal(t, dash.From[0], serve.From[1], "the same KubeRay operator peer as the dashboard rule")

	// Owned by the AIPlatform so it is removed with it.
	require.Len(t, np.OwnerReferences, 1)
	assert.Equal(t, "test-platform", np.OwnerReferences[0].Name)
	assert.Equal(t, "splunk-ai-operator", np.Labels["app.kubernetes.io/managed-by"])
}

// The Helm chart installs KubeRay in the release namespace and sets
// KUBERAY_OPERATOR_NAMESPACE to it.
func TestReconcileNetworkPolicies_KubeRayNamespaceFromEnv(t *testing.T) {
	t.Setenv(kubeRayNamespaceEnv, "splunk-ai-operator-system")
	p := newNetworkPolicyTestPlatform()
	r := newNetworkPolicyTestReconciler(t, p)

	require.NoError(t, r.ReconcileNetworkPolicies(context.Background(), p))

	np := getNetworkPolicy(t, r, "test-platform-ray-trusted-access")
	dash := np.Spec.Ingress[1]
	assert.Equal(t, []int32{8265}, portNumbers(dash.Ports))
	assert.Equal(t, map[string]string{"kubernetes.io/metadata.name": "splunk-ai-operator-system"},
		dash.From[0].NamespaceSelector.MatchLabels)
	serve := np.Spec.Ingress[3]
	assert.Equal(t, map[string]string{"kubernetes.io/metadata.name": "splunk-ai-operator-system"},
		serve.From[1].NamespaceSelector.MatchLabels)
}

func receivedEvents(r *AIPlatformReconciler) []string {
	rec := r.Recorder.(*record.FakeRecorder)
	var events []string
	for {
		select {
		case e := <-rec.Events:
			events = append(events, e)
		default:
			return events
		}
	}
}

// With spec.ingress enabled, Ray Serve also admits the Ingress controller,
// but never every pod (PSB SEC-OFF-DEFT-5, CCF-18273; CCF-18209).
func TestReconcileNetworkPolicies_RayServeWithIngress(t *testing.T) {
	openShiftRouter := networkingv1.NetworkPolicyPeer{
		NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
			"policy-group.network.openshift.io/ingress": "",
		}},
	}

	t.Run("OpenShift router only when no controller namespace is set", func(t *testing.T) {
		t.Setenv(ingressControllerNamespaceEnv, "")
		p := newNetworkPolicyTestPlatform()
		p.Spec.Ingress = &aiApi.IngressSpec{Enabled: true}
		r := newNetworkPolicyTestReconciler(t, p)

		require.NoError(t, r.ReconcileNetworkPolicies(context.Background(), p))

		serve := getNetworkPolicy(t, r, "test-platform-ray-trusted-access").Spec.Ingress[3]
		require.Len(t, serve.From, 3)
		assert.Equal(t, openShiftRouter, serve.From[2])
		for _, peer := range serve.From {
			assert.False(t, peer.PodSelector == nil && peer.NamespaceSelector != nil &&
				len(peer.NamespaceSelector.MatchLabels) == 0, "Ray Serve must not admit every namespace")
		}
		// The policies are reconciled in map order, so the warning can come
		// before or after the Created events.
		warned := false
		for _, e := range receivedEvents(r) {
			if strings.Contains(e, "Warning IngressControllerNamespaceNotSet") {
				warned = true
			}
		}
		assert.True(t, warned, "expected an IngressControllerNamespaceNotSet Warning event")
	})

	t.Run("also the namespace in INGRESS_CONTROLLER_NAMESPACE", func(t *testing.T) {
		t.Setenv(ingressControllerNamespaceEnv, "ingress-nginx")
		p := newNetworkPolicyTestPlatform()
		p.Spec.Ingress = &aiApi.IngressSpec{Enabled: true}
		r := newNetworkPolicyTestReconciler(t, p)

		require.NoError(t, r.ReconcileNetworkPolicies(context.Background(), p))

		serve := getNetworkPolicy(t, r, "test-platform-ray-trusted-access").Spec.Ingress[3]
		require.Len(t, serve.From, 4)
		assert.Equal(t, openShiftRouter, serve.From[2])
		assert.Equal(t, map[string]string{"kubernetes.io/metadata.name": "ingress-nginx"},
			serve.From[3].NamespaceSelector.MatchLabels)
		assert.Nil(t, serve.From[3].PodSelector)
		for _, e := range receivedEvents(r) {
			assert.NotContains(t, e, "IngressControllerNamespaceNotSet")
		}
	})

	t.Run("turning the Ingress off removes the controller peers", func(t *testing.T) {
		t.Setenv(ingressControllerNamespaceEnv, "ingress-nginx")
		p := newNetworkPolicyTestPlatform()
		p.Spec.Ingress = &aiApi.IngressSpec{Enabled: true}
		r := newNetworkPolicyTestReconciler(t, p)
		ctx := context.Background()
		require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))

		p.Spec.Ingress.Enabled = false
		require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))

		serve := getNetworkPolicy(t, r, "test-platform-ray-trusted-access").Spec.Ingress[3]
		assert.Len(t, serve.From, 2)
	})
}

func TestReconcileNetworkPolicies_WeaviatePolicy(t *testing.T) {
	p := newNetworkPolicyTestPlatform()
	r := newNetworkPolicyTestReconciler(t, p)

	require.NoError(t, r.ReconcileNetworkPolicies(context.Background(), p))

	np := getNetworkPolicy(t, r, "test-platform-weaviate-trusted-access")
	assert.Equal(t, map[string]string{"app": "test-platform-weaviate"}, np.Spec.PodSelector.MatchLabels,
		"must match the Weaviate StatefulSet pod labels")
	require.Len(t, np.Spec.Ingress, 1)
	rule := np.Spec.Ingress[0]
	assert.ElementsMatch(t, []int32{8080, 50051}, portNumbers(rule.Ports))
	require.Len(t, rule.From, 1)
	assert.Nil(t, rule.From[0].NamespaceSelector)
	assert.Equal(t, map[string]string{common.VectorDBClientLabel: "true"}, rule.From[0].PodSelector.MatchLabels)
}

func TestReconcileNetworkPolicies_RestoresDrift(t *testing.T) {
	p := newNetworkPolicyTestPlatform()
	r := newNetworkPolicyTestReconciler(t, p)
	ctx := context.Background()
	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))

	np := getNetworkPolicy(t, r, "test-platform-weaviate-trusted-access")
	all := intstr.FromInt32(8080)
	np.Spec.Ingress = []networkingv1.NetworkPolicyIngressRule{{Ports: []networkingv1.NetworkPolicyPort{{Port: &all}}}}
	require.NoError(t, r.Update(ctx, np))

	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))
	np = getNetworkPolicy(t, r, "test-platform-weaviate-trusted-access")
	require.Len(t, np.Spec.Ingress[0].From, 1, "a hand-made open rule must be replaced")
}
