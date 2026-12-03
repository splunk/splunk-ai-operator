package ai_platform

import (
	"context"
	"testing"

	rayv1 "github.com/ray-project/kuberay/ray-operator/apis/ray/v1"
	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/splunk/splunk-ai-operator/pkg/ai/features/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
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

func newNetworkPolicyTestReconciler(t *testing.T, p *aiApi.AIPlatform, objects ...client.Object) *AIPlatformReconciler {
	t.Helper()
	s := setupSchemeForTestsWithIngress()
	require.NoError(t, rayv1.AddToScheme(s))
	fc := fake.NewClientBuilder().WithScheme(s).WithObjects(append(objects, p)...).Build()
	return &AIPlatformReconciler{Client: fc, Scheme: s, Recorder: record.NewFakeRecorder(20)}
}

func rayServiceForPolicyTest(p *aiApi.AIPlatform) *rayv1.RayService {
	return &rayv1.RayService{ObjectMeta: metav1.ObjectMeta{
		Name: p.Name, Namespace: p.Namespace, UID: types.UID(p.Name + "-service"),
		OwnerReferences: []metav1.OwnerReference{{
			APIVersion: aiApi.GroupVersion.String(), Kind: "AIPlatform", Name: p.Name, UID: p.UID,
		}},
	}}
}

func rayClusterForPolicyTest(service *rayv1.RayService, name string) *rayv1.RayCluster {
	return &rayv1.RayCluster{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: service.Namespace, UID: types.UID(name + "-uid"),
		OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(service, rayv1.GroupVersion.WithKind("RayService"))},
	}}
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

	// Rule 2: the KubeRay operator can also use the dashboard API.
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
		assert.NotContains(t, []int32{8265, 10001, 6379, 52365}, port.Port.IntVal,
			"trusted-access port %d must not be open to every peer", port.Port.IntVal)
	}

	// Rule 4: Ray Serve stays within the namespace and also admits KubeRay.
	serve := np.Spec.Ingress[3]
	assert.Equal(t, []int32{8000}, portNumbers(serve.Ports))
	assert.ElementsMatch(t, []networkingv1.NetworkPolicyPeer{
		{PodSelector: &metav1.LabelSelector{}},
		dash.From[0],
	}, serve.From)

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
	assert.Contains(t, np.Spec.Ingress[3].From, dash.From[0])
}

func TestReconcileNetworkPolicies_RayServeWithIngress(t *testing.T) {
	t.Setenv(ingressControllerNamespaceEnv, "")
	ctx := context.Background()
	p := newNetworkPolicyTestPlatform()
	p.Spec.Ingress = &aiApi.IngressSpec{Enabled: true}
	other := p.DeepCopy()
	other.Name, other.UID, other.Spec.Ingress = "other-platform", "other-platform-uid", nil
	service, otherService := rayServiceForPolicyTest(p), rayServiceForPolicyTest(other)
	active, otherCluster := rayClusterForPolicyTest(service, "active"), rayClusterForPolicyTest(otherService, "other")
	active.Finalizers = []string{"test.example.com/hold"}
	router := networkingv1.NetworkPolicyPeer{NamespaceSelector: &metav1.LabelSelector{
		MatchLabels: map[string]string{"policy-group.network.openshift.io/ingress": ""},
	}}
	legacy := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{
		Namespace: p.Namespace, Name: rayNetworkPolicyName(p),
		OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(p, aiApi.GroupVersion.WithKind("AIPlatform"))},
	}, Spec: buildRayNetworkPolicySpec()}
	legacy.Spec.Ingress[3].From = append(legacy.Spec.Ingress[3].From, router)
	r := newNetworkPolicyTestReconciler(t, p, other, service, otherService, active, otherCluster, legacy)

	require.NoError(t, r.ReconcileNetworkPolicies(ctx, other))
	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))
	getScoped := func() *networkingv1.NetworkPolicy {
		t.Helper()
		policy := getNetworkPolicy(t, r, rayServeIngressPolicyName(p))
		require.Len(t, policy.Spec.Ingress, 1)
		assert.Equal(t, []int32{8000}, portNumbers(policy.Spec.Ingress[0].Ports))
		return policy
	}
	scoped := getScoped()
	assert.Equal(t, []networkingv1.NetworkPolicyPeer{router}, scoped.Spec.Ingress[0].From)
	assert.Equal(t, buildRayNetworkPolicySpec(), getNetworkPolicy(t, r, rayNetworkPolicyName(p)).Spec)
	selector, err := metav1.LabelSelectorAsSelector(&scoped.Spec.PodSelector)
	require.NoError(t, err)
	assert.True(t, selector.Matches(labels.Set{rayClusterLabel: active.Name, "ray.io/is-ray-node": "yes", "app.kubernetes.io/created-by": "kuberay-operator"}))
	assert.False(t, selector.Matches(labels.Set{rayClusterLabel: otherCluster.Name, "ray.io/is-ray-node": "yes", "app.kubernetes.io/created-by": "kuberay-operator"}))
	rec := r.Recorder.(*record.FakeRecorder)
	var events []string
	for len(rec.Events) > 0 {
		events = append(events, <-rec.Events)
	}
	assert.Contains(t, events, "Warning IngressControllerNamespaceNotSet spec.ingress is enabled but "+
		"INGRESS_CONTROLLER_NAMESPACE is not set. Only the OpenShift router is added as an Ingress peer for Ray Serve (port 8000)")

	t.Setenv(ingressControllerNamespaceEnv, "ingress-nginx")
	controller := networkingv1.NetworkPolicyPeer{NamespaceSelector: &metav1.LabelSelector{
		MatchLabels: map[string]string{"kubernetes.io/metadata.name": "ingress-nginx"},
	}}
	replacement := rayClusterForPolicyTest(service, "replacement")
	require.NoError(t, r.Create(ctx, replacement))
	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))
	scoped = getScoped()
	assert.ElementsMatch(t, []networkingv1.NetworkPolicyPeer{router, controller}, scoped.Spec.Ingress[0].From)
	assert.Equal(t, []string{"active", "replacement"}, scoped.Spec.PodSelector.MatchExpressions[0].Values)
	for len(rec.Events) > 0 {
		assert.NotContains(t, <-rec.Events, "IngressControllerNamespaceNotSet")
	}

	require.NoError(t, r.Delete(ctx, active))
	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))
	assert.Equal(t, []string{"replacement"}, getScoped().Spec.PodSelector.MatchExpressions[0].Values)
	p.Spec.Ingress.Enabled = false
	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))
	err = r.Get(ctx, client.ObjectKeyFromObject(scoped), &networkingv1.NetworkPolicy{})
	assert.True(t, apierrors.IsNotFound(err))
}

func TestReconcileNetworkPolicies_WithholdsIngressOnLabelConflict(t *testing.T) {
	t.Setenv(ingressControllerNamespaceEnv, "ingress-nginx")
	ctx := context.Background()
	p := newNetworkPolicyTestPlatform()
	p.Spec.Ingress = &aiApi.IngressSpec{Enabled: true}
	service := rayServiceForPolicyTest(p)
	target := rayClusterForPolicyTest(service, "active")
	foreign := rayClusterForPolicyTest(&rayv1.RayService{ObjectMeta: metav1.ObjectMeta{
		Namespace: p.Namespace, Name: service.Name, UID: "foreign-service-uid",
	}}, "foreign")
	foreign.Spec.WorkerGroupSpecs = []rayv1.WorkerGroupSpec{{
		Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{rayClusterLabel: target.Name}}},
	}}
	claimant := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: "foreign-worker", Namespace: p.Namespace,
		Labels: map[string]string{
			rayClusterLabel: target.Name, "ray.io/is-ray-node": "yes", "app.kubernetes.io/created-by": "kuberay-operator",
		},
		OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(foreign, rayv1.GroupVersion.WithKind("RayCluster"))},
	}}
	r := newNetworkPolicyTestReconciler(t, p, service, target, foreign, claimant)
	key := client.ObjectKey{Namespace: p.Namespace, Name: rayServeIngressPolicyName(p)}
	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))
	require.True(t, apierrors.IsNotFound(r.Get(ctx, key, &networkingv1.NetworkPolicy{})))
	assert.Contains(t, <-r.Recorder.(*record.FakeRecorder).Events, "RayServeIngressLabelConflict")

	require.NoError(t, r.Delete(ctx, claimant))
	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))
	require.True(t, apierrors.IsNotFound(r.Get(ctx, key, &networkingv1.NetworkPolicy{})))

	require.NoError(t, r.Delete(ctx, foreign))
	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))
	policy := getNetworkPolicy(t, r, key.Name)
	assert.Equal(t, []string{target.Name}, policy.Spec.PodSelector.MatchExpressions[0].Values)

	// A customer-managed policy collision does not preserve a legacy broad grant.
	policy.OwnerReferences = nil
	require.NoError(t, r.Update(ctx, policy))
	base := getNetworkPolicy(t, r, rayNetworkPolicyName(p))
	base.Spec.Ingress[3].From = append(base.Spec.Ingress[3].From, rayServeIngressPeers()...)
	require.NoError(t, r.Update(ctx, base))
	require.ErrorIs(t, r.ReconcileNetworkPolicies(ctx, p), errNetworkPolicyOwnerConflict)
	assert.Equal(t, buildRayNetworkPolicySpec(), getNetworkPolicy(t, r, base.Name).Spec)

	p.Spec.Ingress.Enabled = false
	require.NoError(t, r.ReconcileNetworkPolicies(ctx, p))
	assert.Equal(t, policy.Spec, getNetworkPolicy(t, r, key.Name).Spec)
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
