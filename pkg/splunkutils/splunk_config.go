package splunkutils

import (
	"context"
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/client"

	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
)

type SplunkSecretResolver interface {
	GetHECToken(ctx context.Context, namespace string, cfg *aiApi.SplunkConfigurationSpec) (string, error)
}

// ValidateAndEnrichSplunkConfig resolves the management endpoint and checks HEC
// credentials when a resolver is supplied. A nil resolver is for consumers
// that only need the JWT issuer.
var ValidateAndEnrichSplunkConfig = func(
	ctx context.Context,
	c client.Client,
	namespace string,
	clusterDomain string,
	cfg *aiApi.SplunkConfigurationSpec,
	resolver SplunkSecretResolver,
) error {
	if cfg.Endpoint == "" {
		if cfg.SplunkCustomResourceRef.Name == "" {
			return fmt.Errorf("SplunkConfiguration must have either Endpoint or SplunkCustomResourceRef set")
		}
		endpoint, err := ResolveSplunkEndpoint(ctx, c, namespace, *cfg, clusterDomain)
		if err != nil {
			return fmt.Errorf("failed to resolve Splunk endpoint: %w", err)
		}
		cfg.Endpoint = endpoint
	}

	if resolver == nil {
		return nil
	}
	// The configuration is tenant-readable, so leave the token in its source.
	_, err := resolver.GetHECToken(ctx, namespace, cfg)
	return err
}
