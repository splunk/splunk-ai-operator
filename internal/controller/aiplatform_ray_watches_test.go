package controller

import (
	"context"
	"testing"

	rayv1 "github.com/ray-project/kuberay/ray-operator/apis/ray/v1"
	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/event"
)

func TestRayIngressWatchOwnershipAndLabelClaims(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	require.NoError(t, aiv1.AddToScheme(scheme))
	require.NoError(t, rayv1.AddToScheme(scheme))
	controller := true
	platform := &aiv1.AIPlatform{ObjectMeta: metav1.ObjectMeta{
		Namespace: "shared", Name: "platform-a", UID: "platform-uid",
	}}
	service := &rayv1.RayService{ObjectMeta: metav1.ObjectMeta{
		Namespace: platform.Namespace, Name: platform.Name, UID: "service-uid",
		OwnerReferences: []metav1.OwnerReference{{APIVersion: aiv1.GroupVersion.String(), Kind: "AIPlatform", Name: platform.Name, UID: platform.UID}},
	}}
	cluster := &rayv1.RayCluster{ObjectMeta: metav1.ObjectMeta{
		Namespace: platform.Namespace, Name: "cluster-a", UID: "cluster-uid",
		OwnerReferences: []metav1.OwnerReference{{APIVersion: rayv1.GroupVersion.String(), Kind: "RayService", Name: service.Name, UID: service.UID, Controller: &controller}},
	}}
	r := &AIPlatformReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(platform, service, cluster).Build()}
	want := []ctrl.Request{{NamespacedName: types.NamespacedName{Namespace: platform.Namespace, Name: platform.Name}}}

	assert.Equal(t, want, r.platformForRayService(ctx, service), "non-controller owner reference")
	assert.Equal(t, want, r.platformsForRayCluster(ctx, cluster), "RayCluster resolves through its RayService")
	foreign := cluster.DeepCopy()
	foreign.Name = "foreign-cluster"
	foreign.OwnerReferences[0].UID = "old-service-uid"
	assert.Empty(t, r.platformsForRayCluster(ctx, foreign), "stale owner UID")
	foreign.Spec.HeadGroupSpec.Template.Labels = map[string]string{rayClusterPodLabel: cluster.Name}
	assert.Equal(t, want, r.platformsForRayCluster(ctx, foreign), "conflicting template prompts the affected owner to reconcile")

	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Namespace: platform.Namespace, Labels: map[string]string{
			rayClusterPodLabel: cluster.Name, "ray.io/is-ray-node": "yes", "app.kubernetes.io/created-by": "kuberay-operator",
		},
	}}
	assert.Equal(t, want, r.platformForRayPod(ctx, pod), "a matching Pod with no verified owner can still be a conflict")
	delete(pod.Labels, "ray.io/is-ray-node")
	assert.Empty(t, r.platformForRayPod(ctx, pod))
}

func TestRayIngressWatchPredicatesSkipStatusChurn(t *testing.T) {
	controller := true
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Labels:          map[string]string{rayClusterPodLabel: "cluster-a", "ray.io/is-ray-node": "yes", "app.kubernetes.io/created-by": "kuberay-operator"},
		OwnerReferences: []metav1.OwnerReference{{UID: "cluster-uid", Controller: &controller}},
	}}
	changedPod := pod.DeepCopy()
	changedPod.Status.Phase = corev1.PodRunning
	podEvents := rayPodWatchPredicate()
	assert.False(t, podEvents.Update(event.UpdateEvent{ObjectOld: pod, ObjectNew: changedPod}))
	changedPod.Labels[rayClusterPodLabel] = "cluster-b"
	assert.True(t, podEvents.Update(event.UpdateEvent{ObjectOld: pod, ObjectNew: changedPod}))

	cluster := &rayv1.RayCluster{}
	changedCluster := cluster.DeepCopy()
	changedCluster.Spec.HeadGroupSpec.Template.Labels = map[string]string{rayClusterPodLabel: "cluster-b"}
	clusterEvents := rayClusterWatchPredicate()
	assert.True(t, clusterEvents.Update(event.UpdateEvent{ObjectOld: cluster, ObjectNew: changedCluster}))
	assert.False(t, clusterEvents.Update(event.UpdateEvent{ObjectOld: cluster, ObjectNew: cluster.DeepCopy()}))
	deleting := cluster.DeepCopy()
	now := metav1.Now()
	deleting.DeletionTimestamp = &now
	assert.True(t, clusterEvents.Update(event.UpdateEvent{ObjectOld: cluster, ObjectNew: deleting}))
}
