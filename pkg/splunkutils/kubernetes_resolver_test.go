package splunkutils

import (
	"context"
	"testing"

	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestKubernetesSecretResolver_GetHECToken(t *testing.T) {
	const ns = "test-ns"
	const remote = "credentials"
	const explicitName = "custom-hec"
	conventionalName := GetNamespaceScopedSecretName(ns)
	ctx := context.Background()

	secret := func(namespace, name, token string) *corev1.Secret {
		return &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Data:       map[string][]byte{"hec_token": []byte(token)},
		}
	}
	conventional := secret(ns, conventionalName, "conventional-token")
	local := secret(ns, explicitName, "local-token")
	other := secret(remote, explicitName, "cross-namespace-token")
	invalid := other.DeepCopy()
	invalid.Data = map[string][]byte{"wrong_key": []byte("fixture-value")}

	tests := []struct {
		name        string
		ref         corev1.SecretReference
		objects     []client.Object
		expectedVal string
		expectedErr string
	}{
		{
			name:        "unnamed reference uses the conventional tenant Secret",
			objects:     []client.Object{conventional},
			expectedVal: "conventional-token",
		},
		{
			name:        "named reference defaults to the workload namespace",
			ref:         corev1.SecretReference{Name: explicitName},
			objects:     []client.Object{conventional, local, other},
			expectedVal: "local-token",
		},
		{
			name:        "named reference uses its explicit namespace",
			ref:         corev1.SecretReference{Namespace: remote, Name: explicitName},
			objects:     []client.Object{conventional, local, other},
			expectedVal: "cross-namespace-token",
		},
		{
			name:        "missing conventional Secret identifies the resolved name",
			expectedErr: `failed to get Splunk HEC secret "test-ns/splunk-test-ns-secret"`,
		},
		{
			name:        "missing explicit Secret does not fall back",
			ref:         corev1.SecretReference{Namespace: remote, Name: explicitName},
			objects:     []client.Object{conventional, local},
			expectedErr: `failed to get Splunk HEC secret "credentials/custom-hec"`,
		},
		{
			name:        "explicit Secret missing the token key does not fall back",
			ref:         corev1.SecretReference{Namespace: remote, Name: explicitName},
			objects:     []client.Object{conventional, local, invalid},
			expectedErr: `secret "credentials/custom-hec" missing hec_token`,
		},
	}

	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Build fake client with test-specific objects
			fakeClient := fake.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(tt.objects...).
				Build()

			resolver := &KubernetesSecretResolver{Client: fakeClient}

			cfg := &aiApi.SplunkConfigurationSpec{SecretRef: tt.ref}
			got, err := resolver.GetHECToken(ctx, ns, cfg)

			if tt.expectedErr == "" {
				require.NoError(t, err)
				assert.Equal(t, tt.expectedVal, got)
			} else {
				require.ErrorContains(t, err, tt.expectedErr)
				assert.Empty(t, got)
			}
		})
	}
}
