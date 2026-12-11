package agentruntime

import (
	"context"
	"strings"
	"testing"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDeploymentNameLeavesRoomForGeneratedPodSuffix(t *testing.T) {
	boundary := strings.Repeat("a", maxRuntimeDeploymentNameLength-len(runtimeDeploymentSuffix))
	require.Equal(t, boundary+runtimeDeploymentSuffix, DeploymentName(boundary))
	for _, service := range []string{boundary + "a", strings.Repeat("a", 63), strings.Repeat("a", 253), "stack.runtime"} {
		t.Run(service, func(t *testing.T) {
			name := DeploymentName(service)
			require.Empty(t, validation.IsDNS1123Label(name+"-1234567890-abcde"))
			require.True(t, strings.HasSuffix(name, runtimeDeploymentSuffix))
			require.NotEqual(t, legacyRuntimeDeploymentName(service), name)
			require.Equal(t, name, DeploymentName(service))
		})
	}
	require.NotEqual(t, DeploymentName(boundary+"a"), DeploymentName(boundary+"b"))
	require.NotEqual(t, DeploymentName("stack.runtime"), DeploymentName("stack-runtime"))
}

func TestReconcileKeepsExistingLegacyDeployment(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/agent-runtime:test")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "docker.io/splunk/agent-runtime-provider-mltk:test")
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "agentcore_operations.loader:MLTKAgentLoader")
	ctx := context.Background()
	scheme := buildAgentRuntimeTestScheme(t)
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{Name: strings.Repeat("a", 63), Namespace: "default", UID: "runtime"},
		Spec:       aiv1.AIServiceSpec{Feature: aiv1.FeatureSpec{Name: "agentruntime", Provider: "mltk"}},
	}
	existing := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: legacyRuntimeDeploymentName(ai.Name), Namespace: ai.Namespace, UID: "legacy",
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(ai, aiv1.GroupVersion.WithKind("AIService"))},
		},
		Spec: appsv1.DeploymentSpec{Replicas: ptr(int32(3))},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(ai, existing).Build()
	r := &AgentRuntimeReconciler{Client: c, Scheme: scheme, Recorder: record.NewFakeRecorder(10)}
	reconcile := func() *appsv1.Deployment {
		t.Helper()
		deployment, err := r.reconcileDeployment(ctx, ai, "")
		require.NoError(t, err)
		require.NoError(t, r.reconcileHPA(ctx, ai, deployment.Name))
		hpa := &autoscalingv2.HorizontalPodAutoscaler{}
		require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: ai.Name + "-agentruntime-hpa"}, hpa))
		require.Equal(t, deployment.Name, hpa.Spec.ScaleTargetRef.Name)
		return deployment
	}

	deployment := reconcile()
	require.Equal(t, existing.Name, deployment.Name)
	require.Equal(t, existing.UID, deployment.UID)
	require.Equal(t, ptr(int32(3)), deployment.Spec.Replicas)
	boundedKey := client.ObjectKey{Namespace: ai.Namespace, Name: DeploymentName(ai.Name)}
	require.True(t, apierrors.IsNotFound(c.Get(ctx, boundedKey, &appsv1.Deployment{})))

	require.NoError(t, c.Delete(ctx, deployment))
	require.Equal(t, boundedKey.Name, reconcile().Name)
	require.True(t, apierrors.IsNotFound(c.Get(ctx, client.ObjectKeyFromObject(existing), &appsv1.Deployment{})))
}
