package ai_platform

import (
	"context"
	"sync"

	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// PSB SEC-OFF-DEFT-5 FR7 (CCF-18273): log the feature configuration of each
// AIPlatform once per operator start and spec change. The installer logs the Routes.
const featuresLogMessage = "AI Pod feature configuration"

// loggedFeatureGenerations maps an AIPlatform UID to the last logged generation.
var loggedFeatureGenerations sync.Map

func featureConfigurationFields(p *aiApi.AIPlatform) []any {
	features := make([]string, 0, len(p.Spec.Features))
	for _, f := range p.Spec.Features {
		feature := f.Name
		if f.Version != "" {
			feature += " " + f.Version
		}
		features = append(features, feature)
	}
	splunkConfigured := p.Spec.SplunkConfiguration.Endpoint != "" ||
		p.Spec.SplunkConfiguration.SplunkCustomResourceRef.Name != ""

	return []any{
		"aiPlatform", client.ObjectKeyFromObject(p).String(),
		"generation", p.Generation,
		"features", features,
		"sidecars", map[string]bool{
			"envoy":              p.Spec.Sidecars.Envoy,
			"otel":               p.Spec.Sidecars.Otel,
			"prometheusOperator": p.Spec.Sidecars.PrometheusOperator,
		},
		// The OTel sidecar is injected only when a Splunk endpoint is set.
		"otelSidecarInRayPods", p.Spec.Sidecars.Otel && splunkConfigured,
		"ingress", ingressEnabled(p),
		"mtls", p.Spec.MTLS.Enabled,
		"networkPolicies", []string{rayNetworkPolicyName(p), weaviateNetworkPolicyName(p)},
		"vendorTelemetryDefault", "off",
		"weaviateProfilerDefault", "off",
	}
}

// logFeatureConfiguration logs the configured state once per AIPlatform generation.
func logFeatureConfiguration(ctx context.Context, p *aiApi.AIPlatform) bool {
	if last, loaded := loggedFeatureGenerations.Swap(p.UID, p.Generation); loaded && last.(int64) == p.Generation {
		return false
	}
	log.FromContext(ctx).Info(featuresLogMessage, featureConfigurationFields(p)...)
	return true
}
