package saia

import (
	"context"
	"testing"

	common "github.com/splunk/splunk-ai-operator/pkg/ai/features/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// The AIPlatform Weaviate NetworkPolicy admits only pods with
// common.VectorDBClientLabel (SEC-CSP-LOGTRUST, CCF-18235). Every SAIA
// workload that connects to Weaviate must carry it; nginx must not.
func Test_vectorDBClientLabel_onlyOnWeaviateClients(t *testing.T) {
	t.Setenv("RELATED_IMAGE_SAIA_API", "saia-v1:latest")
	t.Setenv("RELATED_IMAGE_POST_INSTALL_HOOK", "dummy-hook-image:latest")
	t.Setenv("RELATED_IMAGE_NGINX", "")

	scheme := buildFullTestScheme(t)
	require.NoError(t, batchv1.AddToScheme(scheme))
	ai := newTestAIService()
	ai.Spec.VectorDbUrl = "test-platform-weaviate"

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(ai).Build()
	r := &SaiaReconciler{Client: fakeClient, Scheme: scheme, Recorder: record.NewFakeRecorder(20)}
	ctx := context.Background()

	require.NoError(t, r.reconcileSAIADeployment(ctx, ai))
	require.NoError(t, r.reconcileSAIAv2Deployment(ctx, ai))
	require.NoError(t, r.reconcileSAIAv2Worker(ctx, ai))
	require.NoError(t, r.reconcileNginxConfigMap(ctx, ai))
	require.NoError(t, r.reconcileNginxDeployment(ctx, ai))
	err := r.reconcilePostInstallHook(ctx, ai)
	require.Error(t, err) // sentinel: "created Job ..., waiting for completion"

	clients := map[string]bool{
		"test-saia-deployment":    true,  // SAIA v1 API
		"test-saia-v2-deployment": true,  // SAIA v2 API
		"test-saia-v2-worker":     true,  // SAIA v2 ingestion worker
		"test-saia-nginx":         false, // reverse proxy, no Weaviate access
	}
	for name, wantLabel := range clients {
		dep := &appsv1.Deployment{}
		require.NoError(t, fakeClient.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, dep), name)
		got, ok := dep.Spec.Template.Labels[common.VectorDBClientLabel]
		if wantLabel {
			assert.Equal(t, "true", got, "%s pods must be admitted by the Weaviate NetworkPolicy", name)
			// The selector is immutable; the new label must not be in it.
			_, inSelector := dep.Spec.Selector.MatchLabels[common.VectorDBClientLabel]
			assert.False(t, inSelector, "%s selector must not change", name)
		} else {
			assert.False(t, ok, "%s pods must not reach Weaviate", name)
		}
	}

	job := &batchv1.Job{}
	require.NoError(t, fakeClient.Get(ctx,
		types.NamespacedName{Name: "test-vector-db-setup-posthook", Namespace: "default"}, job))
	assert.Equal(t, "true", job.Spec.Template.Labels[common.VectorDBClientLabel],
		"the schema setup Job writes to Weaviate")
}

// A schema Job made before the upgrade has no client label, so the Weaviate
// NetworkPolicy blocks its pods. If the Job did not complete, the operator
// replaces it with a labelled Job. A completed Job is kept.
func Test_reconcilePostInstallHook_replacesUnlabeledJob(t *testing.T) {
	t.Setenv("RELATED_IMAGE_POST_INSTALL_HOOK", "dummy-hook-image:latest")
	jobKey := types.NamespacedName{Name: "test-vector-db-setup-posthook", Namespace: "default"}

	for _, tc := range []struct {
		name       string
		conditions []batchv1.JobCondition
		replaced   bool
	}{
		{name: "running", replaced: true},
		{name: "failed", replaced: true, conditions: []batchv1.JobCondition{
			{Type: batchv1.JobFailed, Status: corev1.ConditionTrue}}},
		{name: "complete", replaced: false, conditions: []batchv1.JobCondition{
			{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scheme := buildFullTestScheme(t)
			require.NoError(t, batchv1.AddToScheme(scheme))
			ai := newTestAIService()
			ai.Status.SchemaJobId = jobKey.Name
			oldJob := &batchv1.Job{
				ObjectMeta: metav1.ObjectMeta{Name: jobKey.Name, Namespace: jobKey.Namespace},
				Status:     batchv1.JobStatus{Conditions: tc.conditions},
			}
			fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(ai, oldJob).Build()
			r := &SaiaReconciler{Client: fakeClient, Scheme: scheme, Recorder: record.NewFakeRecorder(10)}
			ctx := context.Background()

			err := r.reconcilePostInstallHook(ctx, ai)
			if !tc.replaced {
				require.NoError(t, err)
				assert.Equal(t, jobKey.Name, ai.Status.SchemaJobId)
				require.NoError(t, fakeClient.Get(ctx, jobKey, &batchv1.Job{}))
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "without Weaviate client label")
			assert.Empty(t, ai.Status.SchemaJobId)
			assert.True(t, apierrors.IsNotFound(fakeClient.Get(ctx, jobKey, &batchv1.Job{})))

			// The next reconcile makes the Job again, with the label.
			err = r.reconcilePostInstallHook(ctx, ai)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "created Job")
			newJob := &batchv1.Job{}
			require.NoError(t, fakeClient.Get(ctx, jobKey, newJob))
			assert.Equal(t, "true", newJob.Spec.Template.Labels[common.VectorDBClientLabel])
		})
	}
}
