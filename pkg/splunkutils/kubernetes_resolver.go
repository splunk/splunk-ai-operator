package splunkutils

import (
	"context"
	"fmt"

	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type KubernetesSecretResolver struct {
	Client client.Client
}

// HECSecretKey selects the explicit reference or the shared Secret in the
// workload namespace. A named reference with no namespace is local.
func HECSecretKey(namespace string, ref corev1.SecretReference) client.ObjectKey {
	if ref.Name == "" {
		return client.ObjectKey{Namespace: namespace, Name: GetNamespaceScopedSecretName(namespace)}
	}
	if ref.Namespace != "" {
		namespace = ref.Namespace
	}
	return client.ObjectKey{Namespace: namespace, Name: ref.Name}
}

func (r *KubernetesSecretResolver) GetHECToken(ctx context.Context, namespace string, cfg *aiApi.SplunkConfigurationSpec) (string, error) {
	key := HECSecretKey(namespace, cfg.SecretRef)
	var secret corev1.Secret
	if err := r.Client.Get(ctx, key, &secret); err != nil {
		return "", fmt.Errorf("failed to get Splunk HEC secret %q: %w", key, err)
	}
	hecToken, ok := secret.Data[splunkSecretKeyHecToken]
	if !ok {
		return "", fmt.Errorf("secret %q missing hec_token", key)
	}
	return string(hecToken), nil
}
