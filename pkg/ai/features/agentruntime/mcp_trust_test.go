package agentruntime

import (
	"context"
	"testing"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestRuntimeUsesExplicitSplunkCAForMCP(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "example.com/runtime:test")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "example.com/provider:test")
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "agentcore_operations.loader:MLTKAgentLoader")
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{Name: "cpu-agentruntime-mltk", Namespace: "default", UID: types.UID("runtime")},
		Spec: aiv1.AIServiceSpec{Feature: aiv1.FeatureSpec{Name: "agentruntime", Provider: "mltk"},
			CheckpointDbSecretRef: "checkpoint",
			SplunkConfiguration:   aiv1.SplunkConfigurationSpec{CACertRef: &corev1.LocalObjectReference{Name: "splunk-ca"}}},
	}
	defaultAgentRuntimeSpec(ai)
	scheme := buildAgentRuntimeTestScheme(t)
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(ai).Build()
	r := &AgentRuntimeReconciler{Client: kube, Scheme: scheme, Recorder: record.NewFakeRecorder(10)}
	deployment, err := r.reconcileDeployment(context.Background(), ai)
	require.NoError(t, err)
	container := deployment.Spec.Template.Spec.Containers[0]
	assertEnv(t, container.Env, "SSL_CERT_FILE", "/etc/splunk-mcp-ca/ca.crt")
	assertEnv(t, container.Env, "REQUESTS_CA_BUNDLE", "/etc/splunk-mcp-ca/ca.crt")
	require.Len(t, deployment.Spec.Template.Spec.Volumes, 2)
	volume := deployment.Spec.Template.Spec.Volumes[1]
	require.NotNil(t, volume.Secret)
	assert.Equal(t, "splunk-ca", volume.Secret.SecretName)
	assert.Equal(t, []corev1.KeyToPath{{Key: "ca.crt", Path: "ca.crt"}}, volume.Secret.Items)
	assert.Contains(t, container.VolumeMounts, corev1.VolumeMount{Name: "splunk-mcp-ca", MountPath: "/etc/splunk-mcp-ca", ReadOnly: true})
	// A caller's complete trust bundle continues to take precedence.
	ai.Spec.Feature.Env = map[string]string{"SSL_CERT_FILE": "/custom/complete-ca.pem"}
	deployment, err = r.reconcileDeployment(context.Background(), ai)
	require.NoError(t, err)
	count := 0
	for _, variable := range deployment.Spec.Template.Spec.Containers[0].Env {
		if variable.Name == "SSL_CERT_FILE" {
			count++
			assert.Equal(t, "/custom/complete-ca.pem", variable.Value)
		}
	}
	assert.Equal(t, 1, count)
}
