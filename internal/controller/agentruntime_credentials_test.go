package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
)

const checkpointCanary = "checkpoint-credential-canary-2026"

func agentRuntimePolicyForControllerTest() *aiv1.AgentRuntimeNetworkPolicy {
	return &aiv1.AgentRuntimeNetworkPolicy{
		MetricsDisabled: true,
		DNS:             aiv1.AgentRuntimeNetworkPeer{Namespace: "kube-system", PodSelector: map[string]string{"k8s-app": "kube-dns"}},
		PostgreSQL: aiv1.AgentRuntimeNetworkDestination{
			Peer: aiv1.AgentRuntimeNetworkPeer{PodSelector: map[string]string{"app": "postgres"}},
			Port: 5432,
		},
	}
}

type credentialFaultClient struct {
	client.Client
	fault     string
	statusErr error
}

func (c credentialFaultClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if _, ok := obj.(*corev1.ConfigMap); ok && c.fault == "api" {
		return apierrors.NewBadRequest("rejected object contained " + checkpointCanary)
	}
	return c.Client.Get(ctx, key, obj, opts...)
}

func (c credentialFaultClient) Status() client.SubResourceWriter {
	return credentialStatusWriter{c.Client.Status(), c.statusErr}
}

type credentialStatusWriter struct {
	client.SubResourceWriter
	err error
}

func (w credentialStatusWriter) Update(ctx context.Context, obj client.Object, opts ...client.SubResourceUpdateOption) error {
	if w.err != nil {
		return w.err
	}
	return w.SubResourceWriter.Update(ctx, obj, opts...)
}

// Exercise the outer controller, including its error log, rather than checking
// only the feature's already-sanitized condition message.
func TestAgentRuntimeCredentialDiagnosticsThroughController(t *testing.T) {
	const runtimeName = "credential-runtime"
	resource := schema.GroupResource{Group: aiv1.GroupVersion.Group, Resource: "aiservices"}
	conflict := apierrors.NewConflict(resource, runtimeName, errors.New(checkpointCanary))
	forbidden := apierrors.NewForbidden(resource, runtimeName, errors.New(checkpointCanary))
	tests := []struct {
		name           string
		fault          string
		setupSchema    string
		statusErr      error
		wantError      string
		wantCondition  string
		retryCondition string
	}{
		{name: "plaintext credential", fault: "plaintext", wantError: "PG_PASSWORD"},
		{name: "invalid Secret", fault: "secret", wantError: "DATABASE_URL must be a PostgreSQL URI"},
		{name: "API lookup failure", fault: "api", wantError: "AgentRuntimeConfigMap reconciliation failed"},
		{name: "schema pending", wantCondition: "Pending"},
		{name: "schema superseded", setupSchema: "superseded", wantCondition: "Superseded"},
		{name: "status conflict while schema is pending", statusErr: conflict, retryCondition: "Pending"},
		{name: "status conflict after schema completes", setupSchema: "complete", statusErr: conflict, wantCondition: "Pending", retryCondition: "Succeeded"},
		{name: "status permission failure while schema is pending", statusErr: forbidden, wantError: "cannot persist runtime status; check API availability and operator permissions"},
		{name: "terminal schema failure", setupSchema: "failed", wantError: "schema Job exhausted its retry limit", wantCondition: "Failed"},
		{name: "terminal schema failure with status conflict", setupSchema: "failed", statusErr: conflict, wantError: "schema Job exhausted its retry limit", wantCondition: "Pending"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/runtime:test")
			t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "docker.io/splunk/provider:test")
			t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "provider.loader:Loader")
			t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_SCHEMA_SETUP", "docker.io/splunk/schema@sha256:"+strings.Repeat("a", 64))
			s := runtime.NewScheme()
			require.NoError(t, scheme.AddToScheme(s))
			require.NoError(t, aiv1.AddToScheme(s))
			require.NoError(t, monitoringv1.AddToScheme(s))
			policy := agentRuntimePolicyForControllerTest()
			policy.SLIM = &aiv1.AgentRuntimeNetworkPeer{PodSelector: map[string]string{"app": "slim"}}
			ai := &aiv1.AIService{ObjectMeta: metav1.ObjectMeta{Name: runtimeName, Namespace: "default", UID: "credential-runtime-uid", Generation: 1}, Spec: aiv1.AIServiceSpec{
				Feature:       aiv1.FeatureSpec{Name: "agentruntime", Provider: "mltk", NetworkPolicy: policy},
				AIPlatformUrl: "http://ray:8000", CheckpointDbSecretRef: "checkpoint", Replicas: 1,
			}}
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "checkpoint", Namespace: "default"}, Type: corev1.SecretTypeOpaque, Data: map[string][]byte{
				"DATABASE_URL": []byte("postgresql://user:" + checkpointCanary + "@postgres:5432/checkpoints"),
				"PG_HOST":      []byte("postgres"), "PG_PORT": []byte("5432"), "PG_USER": []byte("user"),
				"PG_PASSWORD": []byte(checkpointCanary), "PG_DBNAME": []byte("checkpoints"),
			}}
			if tc.fault == "plaintext" {
				ai.Spec.Feature.Env = map[string]string{"PG_PASSWORD": checkpointCanary}
			}
			if tc.fault == "secret" {
				secret.Data["DATABASE_URL"] = []byte("postgresql://user:" + checkpointCanary + "%broken@postgres/checkpoints")
			}
			base := fake.NewClientBuilder().WithScheme(s).WithStatusSubresource(&aiv1.AIService{}, &batchv1.Job{}).WithObjects(ai, secret).Build()
			recorder := record.NewFakeRecorder(50)
			var logs bytes.Buffer
			ctx := logf.IntoContext(context.Background(), zap.New(zap.WriteTo(&logs)))
			r := &AIServiceReconciler{Client: base, Scheme: s, Recorder: recorder}
			request := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(ai)}
			stored := &aiv1.AIService{}
			checkSchemaCondition := func(reason string) {
				t.Helper()
				require.NoError(t, base.Get(ctx, request.NamespacedName, stored))
				condition := meta.FindStatusCondition(stored.Status.Conditions, "PostgresSchemaSetupReady")
				require.NotNil(t, condition)
				assert.Equal(t, reason, condition.Reason)
				assert.Equal(t, stored.Generation, condition.ObservedGeneration)
				if reason != "Succeeded" {
					assert.Equal(t, metav1.ConditionFalse, condition.Status)
					assert.True(t, meta.IsStatusConditionFalse(stored.Status.Conditions, "Ready"))
				} else {
					assert.Equal(t, metav1.ConditionTrue, condition.Status)
				}
			}
			if tc.setupSchema != "" {
				_, err := r.Reconcile(ctx, request)
				require.NoError(t, err)
				checkSchemaCondition("Pending")
				jobs := &batchv1.JobList{}
				require.NoError(t, base.List(ctx, jobs, client.InNamespace(ai.Namespace)))
				require.Len(t, jobs.Items, 1)
				job := &jobs.Items[0]
				switch tc.setupSchema {
				case "superseded":
					stored.Spec.Feature.SchemaRetryNonce = "new-schema-input"
					require.NoError(t, base.Update(ctx, stored))
				case "complete":
					job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
					require.NoError(t, base.Status().Update(ctx, job))
				case "failed":
					job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded", Message: checkpointCanary}}
					require.NoError(t, base.Status().Update(ctx, job))
				}
				logs.Reset()
			}
			r.Client = credentialFaultClient{Client: base, fault: tc.fault, statusErr: tc.statusErr}
			result, err := r.Reconcile(ctx, request)
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				assert.Zero(t, result)
				assert.Contains(t, logs.String(), `"level":"error"`)
				assert.Contains(t, logs.String(), "feature reconciliation failed")
				assert.NotContains(t, err.Error(), checkpointCanary)
			} else {
				require.NoError(t, err)
				assert.Equal(t, ctrl.Result{RequeueAfter: 5 * time.Second}, result)
				assert.NotContains(t, logs.String(), `"level":"error"`)
				assert.NotContains(t, logs.String(), "feature reconciliation failed")
			}
			if tc.wantCondition != "" {
				checkSchemaCondition(tc.wantCondition)
			}
			if tc.retryCondition != "" {
				r.Client = base
				result, err := r.Reconcile(ctx, request)
				require.NoError(t, err)
				assert.Equal(t, ctrl.Result{RequeueAfter: 5 * time.Second}, result)
				checkSchemaCondition(tc.retryCondition)
				jobs := &batchv1.JobList{}
				require.NoError(t, base.List(ctx, jobs, client.InNamespace(ai.Namespace)))
				assert.Len(t, jobs.Items, 1, "retry must reuse the existing schema Job")
				assert.NotContains(t, logs.String(), `"level":"error"`)
			}
			assert.NotContains(t, logs.String(), checkpointCanary)
			require.NoError(t, base.Get(ctx, client.ObjectKeyFromObject(ai), stored))
			raw, err := json.Marshal(stored.Status)
			require.NoError(t, err)
			assert.NotContains(t, string(raw), checkpointCanary)
			for _, list := range []client.ObjectList{&corev1.ConfigMapList{}, &appsv1.DeploymentList{}, &batchv1.JobList{}} {
				require.NoError(t, base.List(ctx, list))
				// The test seeds the Job controller's failure message. Check that
				// Operator-authored fields and diagnostics never copy it.
				if jobs, ok := list.(*batchv1.JobList); ok {
					for i := range jobs.Items {
						jobs.Items[i].Status = batchv1.JobStatus{}
					}
				}
				raw, err := json.Marshal(list)
				require.NoError(t, err)
				assert.NotContains(t, string(raw), checkpointCanary)
			}
			for len(recorder.Events) > 0 {
				assert.NotContains(t, <-recorder.Events, checkpointCanary)
			}
		})
	}
}
