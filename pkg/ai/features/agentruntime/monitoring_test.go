package agentruntime

import (
	"context"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestLifecycleCollector(t *testing.T) {
	for _, profile := range []aiv1.AIPlatformProfile{aiv1.AIPlatformProfileCPUOnly, aiv1.AIPlatformProfileFullFeature} {
		t.Run(string(profile), func(t *testing.T) {
			ctx := context.Background()
			platform := &aiv1.AIPlatform{
				ObjectMeta: metav1.ObjectMeta{Name: "stack", Namespace: "fixtures", UID: "platform"},
				Spec:       aiv1.AIPlatformSpec{Profile: profile},
			}
			ai := &aiv1.AIService{
				ObjectMeta: metav1.ObjectMeta{
					Name: FeatureAIServiceName(platform.Name, "mltk"), Namespace: platform.Namespace, UID: "runtime", Generation: 2,
					OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(platform, aiv1.GroupVersion.WithKind("AIPlatform"))},
				},
				Spec: aiv1.AIServiceSpec{Feature: aiv1.FeatureSpec{Name: "agentruntime"}, Replicas: 1},
			}
			deployment := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: DeploymentName(ai.Name), Namespace: ai.Namespace, Generation: 3,
					OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(ai, aiv1.GroupVersion.WithKind("AIService"))},
				},
				Spec:   appsv1.DeploymentSpec{Replicas: ptr(int32(3))},
				Status: appsv1.DeploymentStatus{ObservedGeneration: 3, AvailableReplicas: 3},
			}
			// A fullfeature upgrade may still be using the original Deployment.
			if profile == aiv1.AIPlatformProfileFullFeature {
				deployment.Name = legacyRuntimeDeploymentName(ai.Name)
			}
			setRuntimeCondition(ai, schemaReady, metav1.ConditionTrue, "Succeeded", "synthetic sensitive text")
			setRuntimeCondition(ai, "Ready", metav1.ConditionTrue, "Available", "")
			setRuntimeCondition(ai, endpointReady, metav1.ConditionTrue, "Available", "")
			other := &aiv1.AIService{ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: ai.Namespace},
				Spec: aiv1.AIServiceSpec{Feature: aiv1.FeatureSpec{Name: "slim"}}}
			reader := fake.NewClientBuilder().WithScheme(buildAgentRuntimeTestScheme(t)).
				WithObjects(ai, platform, deployment, other).WithStatusSubresource(ai, deployment).Build()
			registry := prometheus.NewPedanticRegistry()
			registry.MustRegister(NewLifecycleCollector(reader))
			gather := func() map[string]float64 {
				t.Helper()
				families, err := registry.Gather()
				require.NoError(t, err)
				samples := map[string]float64{}
				for _, family := range families {
					for _, sample := range family.Metric {
						labels := map[string]string{}
						for _, label := range sample.Label {
							labels[label.GetName()] = label.GetValue()
						}
						require.Equal(t, ai.Namespace, labels["ai_namespace"])
						require.Equal(t, ai.Name, labels["ai_service"])
						require.Equal(t, string(profile), labels["profile"])
						key := strings.TrimPrefix(family.GetName(), "splunk_ai_agentruntime_")
						if status, ok := labels["status"]; ok {
							key += "/" + status
							require.Len(t, labels, 4)
						} else {
							require.Len(t, labels, 3)
						}
						samples[key] = sample.GetGauge().GetValue()
					}
				}
				return samples
			}

			healthy := map[string]float64{"schema_status/succeeded": 1, "ready": 1, "endpoint_ready": 1,
				"desired_replicas": 3, "available_replicas": 3}
			require.Equal(t, healthy, gather())
			require.NoError(t, reader.Get(ctx, client.ObjectKeyFromObject(ai), ai))
			for reason, state := range map[string]string{"Failed": "failed", "TimedOut": "timed_out", "Pending": "pending"} {
				setRuntimeCondition(ai, schemaReady, metav1.ConditionFalse, reason, "synthetic sensitive text")
				setRuntimeCondition(ai, "Ready", metav1.ConditionFalse, reason, "")
				setRuntimeCondition(ai, endpointReady, metav1.ConditionUnknown, "Blocked", "")
				require.NoError(t, reader.Status().Update(ctx, ai))
				require.Equal(t, map[string]float64{"schema_status/" + state: 1, "ready": 0,
					"desired_replicas": 3, "available_replicas": 3}, gather())
			}

			require.NoError(t, reader.Get(ctx, client.ObjectKeyFromObject(deployment), deployment))
			deployment.Status.AvailableReplicas = 0
			require.NoError(t, reader.Status().Update(ctx, deployment))
			setRuntimeCondition(ai, schemaReady, metav1.ConditionTrue, "Succeeded", "")
			setRuntimeCondition(ai, "Ready", metav1.ConditionFalse, "EndpointsPending", "")
			setRuntimeCondition(ai, endpointReady, metav1.ConditionFalse, "EndpointsPending", "")
			require.NoError(t, reader.Status().Update(ctx, ai))
			require.Equal(t, map[string]float64{"schema_status/succeeded": 1, "ready": 0,
				"endpoint_ready": 0, "desired_replicas": 3, "available_replicas": 0}, gather())

			deployment.Status.ObservedGeneration--
			require.NoError(t, reader.Status().Update(ctx, deployment))
			condition := meta.FindStatusCondition(ai.Status.Conditions, endpointReady)
			condition.ObservedGeneration--
			require.NoError(t, reader.Status().Update(ctx, ai))
			require.Equal(t, map[string]float64{"schema_status/succeeded": 1, "ready": 0}, gather())
			require.NoError(t, reader.Delete(ctx, ai))
			require.Empty(t, gather())
		})
	}
}
