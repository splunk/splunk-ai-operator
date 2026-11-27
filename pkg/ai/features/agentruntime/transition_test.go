package agentruntime

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

func TestRuntimeReconcileReversibleTransition(t *testing.T) {
	for _, profile := range []aiv1.AIPlatformProfile{aiv1.AIPlatformProfileCPUOnly, aiv1.AIPlatformProfileFullFeature} {
		t.Run(string(profile), func(t *testing.T) {
			const (
				baselineKey = "RELATED_IMAGE_AGENT_RUNTIME_BASE_BASELINE"
				targetKey   = "RELATED_IMAGE_AGENT_RUNTIME_BASE_TARGET"
				setting     = "LOG_LEVEL"
			)
			ctx := context.Background()
			baselineImage := "runtime.example/base@sha256:" + strings.Repeat("a", 64)
			targetImage := "runtime.example/base@sha256:" + strings.Repeat("b", 64)
			t.Setenv(baselineKey, baselineImage)
			t.Setenv(targetKey, targetImage)
			platform := platformWith(profile, profile == aiv1.AIPlatformProfileFullFeature)
			r, ai, job := schemaTestReconcilerWithPlatform(t, platform)
			ai.Spec.RuntimeVersion = "baseline"
			ai.Spec.Feature.Env = map[string]string{setting: "info"}
			require.NoError(t, r.Update(ctx, ai))
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
			require.NoError(t, r.Status().Update(ctx, job))
			require.NoError(t, r.Reconcile(ctx, ai))
			installHealthyRuntime(t, r, ai)
			require.NoError(t, r.Reconcile(ctx, ai))
			assertConditionTrue(t, ai.Status.Conditions, "Ready")

			depKey := client.ObjectKey{Namespace: ai.Namespace, Name: ai.Name + "-agentruntime-deployment"}
			getDeployment := func() *appsv1.Deployment {
				t.Helper()
				dep := &appsv1.Deployment{}
				require.NoError(t, r.Get(ctx, depKey, dep))
				return dep
			}
			baseline := getDeployment()
			svcKey := client.ObjectKey{Namespace: ai.Namespace, Name: ServiceName(ai.Name)}
			var svc corev1.Service
			require.NoError(t, r.Get(ctx, svcKey, &svc))
			secretKey := client.ObjectKey{Namespace: ai.Namespace, Name: ai.Spec.CheckpointDbSecretRef}
			var secret corev1.Secret
			require.NoError(t, r.Get(ctx, secretKey, &secret))
			schema := *agentRuntimeSchemaStatus(t, ai)
			assertSnapshot := func(phase, image, value string, ready bool) {
				t.Helper()
				dep := getDeployment()
				assert.Equal(t, baseline.UID, dep.UID)
				assert.Equal(t, baseline.Spec.Replicas, dep.Spec.Replicas)
				require.Len(t, dep.Spec.Template.Spec.Containers, 1)
				assert.Equal(t, image, dep.Spec.Template.Spec.Containers[0].Image)
				assert.Contains(t, dep.Spec.Template.Spec.Containers[0].Env, corev1.EnvVar{Name: setting, Value: value})
				assertCheckpointReference(t, dep.Spec.Template.Spec, &secret)
				var actualService corev1.Service
				require.NoError(t, r.Get(ctx, svcKey, &actualService))
				assert.Equal(t, svc.UID, actualService.UID)
				assert.Equal(t, svc.Spec.ClusterIP, actualService.Spec.ClusterIP)
				assert.Equal(t, svc.ResourceVersion, actualService.ResourceVersion)
				var actualSecret corev1.Secret
				require.NoError(t, r.Get(ctx, secretKey, &actualSecret))
				assert.Equal(t, secret.ResourceVersion, actualSecret.ResourceVersion)
				var jobs batchv1.JobList
				require.NoError(t, r.List(ctx, &jobs, client.InNamespace(ai.Namespace)))
				require.Len(t, jobs.Items, 1)
				assert.Equal(t, job.Name, jobs.Items[0].Name)
				assert.Equal(t, job.ResourceVersion, jobs.Items[0].ResourceVersion)
				assertCheckpointReference(t, jobs.Items[0].Spec.Template.Spec, &secret)
				assert.Equal(t, schema, *agentRuntimeSchemaStatus(t, ai))
				status := metav1.ConditionFalse
				if ready {
					status = metav1.ConditionTrue
				}
				condition := meta.FindStatusCondition(ai.Status.Conditions, "Ready")
				require.NotNil(t, condition)
				assert.Equal(t, status, condition.Status)
				assert.Equal(t, ai.Generation, condition.ObservedGeneration)
				// Record only the workload fields and references relevant to the
				// transition. Secret data, arbitrary env and messages stay out of evidence.
				gates := make(map[string]any)
				for _, kind := range []string{schemaReady, deploymentReady, serviceReady, endpointReady, "Ready"} {
					gate := meta.FindStatusCondition(ai.Status.Conditions, kind)
					require.NotNil(t, gate)
					gates[kind] = map[string]any{"status": gate.Status, "reason": gate.Reason, "observedGeneration": gate.ObservedGeneration}
				}
				evidence, err := json.Marshal(map[string]any{
					"phase": phase, "profile": profile,
					"deployment": map[string]any{
						"name": dep.Name, "uid": dep.UID, "resourceVersion": dep.ResourceVersion,
						"templateHash": stableHash(dep.Spec.Template), "runtimeImage": dep.Spec.Template.Spec.Containers[0].Image,
						"carrierImage": dep.Spec.Template.Spec.InitContainers[0].Image, "logLevel": value,
						"checkpointSecretRef": dep.Spec.Template.Spec.Containers[0].EnvFrom[0].SecretRef.Name,
					},
					"service": map[string]any{"name": actualService.Name, "uid": actualService.UID, "clusterIP": actualService.Spec.ClusterIP},
					"schemaJob": map[string]any{
						"name": jobs.Items[0].Name, "resourceVersion": jobs.Items[0].ResourceVersion,
						"digest": schema.ImageDigest, "appliedHash": schema.AppliedHash,
						"checkpointSecretRef": jobs.Items[0].Spec.Template.Spec.Containers[0].EnvFrom[0].SecretRef.Name,
					},
					"conditions": gates,
				})
				require.NoError(t, err)
				t.Logf("transitionSnapshot=%s", evidence)
			}
			apply := func(version, level string) {
				t.Helper()
				ai.Spec.RuntimeVersion = version
				ai.Spec.Feature.Env[setting] = level
				ai.Generation++ // The local fake API does not increment generations.
				require.NoError(t, r.Update(ctx, ai))
				require.NoError(t, r.Reconcile(ctx, ai))
			}
			assertSnapshot("baseline", baselineImage, "info", true)
			apply("target", "warning")
			assertSnapshot("upgrading", targetImage, "warning", false)
			completeRuntimeTransition(t, r, ai, getDeployment(), "target")
			assertSnapshot("upgraded", targetImage, "warning", true)
			apply("baseline", "info")
			assertSnapshot("rolling-back", baselineImage, "info", false)
			completeRuntimeTransition(t, r, ai, getDeployment(), "rollback")
			assertSnapshot("rolled-back", baselineImage, "info", true)
			assert.Equal(t, baseline.Spec.Template, getDeployment().Spec.Template)

			// An operator image mapping can change without a new AIService
			// generation. The old Deployment still looks fully ready in the cache.
			t.Setenv(baselineKey, targetImage)
			generation := ai.Generation
			fresh := r.Client
			stale := &staleRuntimeDeploymentRead{Client: fresh, previous: getDeployment()}
			r.Client = stale
			require.NoError(t, r.Reconcile(ctx, ai))
			r.Client = fresh
			require.True(t, stale.served, "expected the observer to see the previous Deployment")
			assert.Equal(t, generation, ai.Generation)
			assertSnapshot("stale-observation", targetImage, "info", false)
			assert.Equal(t, "DeploymentTemplatePending", meta.FindStatusCondition(ai.Status.Conditions, "Ready").Reason)

			failed := getDeployment()
			failed.Status.UpdatedReplicas = 0
			failed.Status.Conditions = []appsv1.DeploymentCondition{{Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse, Reason: "ProgressDeadlineExceeded", Message: "private-rollout-canary"}}
			require.NoError(t, r.Status().Update(ctx, failed))
			require.NoError(t, r.Reconcile(ctx, ai))
			assertSnapshot("failed", targetImage, "info", false)
			condition := meta.FindStatusCondition(ai.Status.Conditions, "Ready")
			assert.Equal(t, "RolloutDeadlineExceeded", condition.Reason)
			assert.NotContains(t, condition.Message, "private-rollout-canary")

			t.Setenv(baselineKey, baselineImage)
			require.NoError(t, r.Reconcile(ctx, ai))
			completeRuntimeTransition(t, r, ai, getDeployment(), "recovered")
			assertSnapshot("recovered", baselineImage, "info", true)
			beforeStatus := ai.DeepCopy()
			beforeDeployment := getDeployment()
			require.NoError(t, r.Reconcile(ctx, ai))
			assertSnapshot("unchanged", baselineImage, "info", true)
			assert.Equal(t, beforeDeployment.ResourceVersion, getDeployment().ResourceVersion)
			assert.Equal(t, beforeStatus.ResourceVersion, ai.ResourceVersion)
		})
	}
}

// Fake the rollout controllers converging on the current Deployment. Keep the
// Service in place and publish a new backend with a new Pod and ReplicaSet UID.
func completeRuntimeTransition(t *testing.T, r *AgentRuntimeReconciler, ai *aiv1.AIService, dep *appsv1.Deployment, revision string) {
	t.Helper()
	ctx := context.Background()
	dep.Status = appsv1.DeploymentStatus{ObservedGeneration: dep.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}
	require.NoError(t, r.Status().Update(ctx, dep))
	slice := &discoveryv1.EndpointSlice{}
	require.NoError(t, r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: ai.Name + "-endpoints"}, slice))
	oldPod := &corev1.Pod{}
	require.NoError(t, r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: slice.Endpoints[0].TargetRef.Name}, oldPod))
	oldRS := &appsv1.ReplicaSet{}
	require.NoError(t, r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: metav1.GetControllerOf(oldPod).Name}, oldRS))
	rs := &appsv1.ReplicaSet{ObjectMeta: metav1.ObjectMeta{Name: ai.Name + "-rs-" + revision, Namespace: ai.Namespace, UID: types.UID("rs-" + revision), Labels: agentRuntimeSelectorLabels(ai)}, Spec: appsv1.ReplicaSetSpec{Template: *dep.Spec.Template.DeepCopy()}}
	require.NoError(t, controllerutil.SetControllerReference(dep, rs, r.Scheme))
	require.NoError(t, r.Create(ctx, rs))
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: ai.Name + "-pod-" + revision, Namespace: ai.Namespace, UID: types.UID("pod-" + revision), Labels: agentRuntimeSelectorLabels(ai)}, Spec: *dep.Spec.Template.Spec.DeepCopy(), Status: *oldPod.Status.DeepCopy()}
	require.NoError(t, controllerutil.SetControllerReference(rs, pod, r.Scheme))
	require.NoError(t, r.Create(ctx, pod))
	slice.Endpoints[0].TargetRef.Name = pod.Name
	slice.Endpoints[0].TargetRef.UID = pod.UID
	require.NoError(t, r.Update(ctx, slice))
	require.NoError(t, r.Delete(ctx, oldPod))
	require.NoError(t, r.Delete(ctx, oldRS))
	require.NoError(t, r.Reconcile(ctx, ai))
}

type staleRuntimeDeploymentRead struct {
	client.Client
	previous *appsv1.Deployment
	patched  bool
	served   bool
}

func (c *staleRuntimeDeploymentRead) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	err := c.Client.Patch(ctx, obj, patch, opts...)
	if _, deployment := obj.(*appsv1.Deployment); deployment && err == nil {
		c.patched = true
	}
	return err
}

func (c *staleRuntimeDeploymentRead) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if dep, deployment := obj.(*appsv1.Deployment); deployment && c.patched && !c.served && key == client.ObjectKeyFromObject(c.previous) {
		c.previous.DeepCopyInto(dep)
		c.served = true
		return nil
	}
	return c.Client.Get(ctx, key, obj, opts...)
}
