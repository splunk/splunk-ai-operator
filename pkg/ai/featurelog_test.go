package ai_platform

import (
	"context"
	"testing"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

func featureFields(t *testing.T, kv []any) map[string]any {
	t.Helper()
	require.Zero(t, len(kv)%2, "key/value pairs")
	fields := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		fields[kv[i].(string)] = kv[i+1]
	}
	return fields
}

// PSB SEC-OFF-DEFT-5 FR7 (CCF-18273): the feature line names every feature,
// sidecar and network setting of the AIPlatform.
func TestFeatureConfigurationFields(t *testing.T) {
	p := &aiApi.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{
			Name: "platform", Namespace: "ai-pod", UID: types.UID("features-uid"), Generation: 3,
		},
		Spec: aiApi.AIPlatformSpec{
			Features: []aiApi.FeatureSpec{{Name: "saia", Version: "1.1.0"}, {Name: "slim"}},
			Sidecars: aiApi.SidecarSpec{Otel: true, PrometheusOperator: true},
			Ingress:  &aiApi.IngressSpec{Enabled: true},
		},
	}

	f := featureFields(t, featureConfigurationFields(p))
	assert.Equal(t, "ai-pod/platform", f["aiPlatform"])
	assert.Equal(t, int64(3), f["generation"])
	assert.Equal(t, []string{"saia 1.1.0", "slim"}, f["features"])
	assert.Equal(t, map[string]bool{"envoy": false, "otel": true, "prometheusOperator": true}, f["sidecars"])
	assert.Equal(t, false, f["otelSidecarInRayPods"], "no Splunk endpoint, so no OTel sidecar")
	assert.Equal(t, true, f["ingress"])
	assert.Equal(t, false, f["mtls"])
	assert.Equal(t, []string{"platform-ray-trusted-access", "platform-weaviate-trusted-access"}, f["networkPolicies"])
	assert.Equal(t, "off", f["vendorTelemetryDefault"])
	assert.Equal(t, "off", f["weaviateProfilerDefault"])

	p.Spec.SplunkConfiguration.Endpoint = "https://splunk.example.com:8088"
	assert.Equal(t, true, featureFields(t, featureConfigurationFields(p))["otelSidecarInRayPods"])
}

// The line is logged on the first reconcile after the operator starts and after
// every spec change, not on every reconcile.
func TestLogFeatureConfiguration_OncePerGeneration(t *testing.T) {
	var lines []string
	ctx := logr.NewContext(context.Background(), funcr.New(func(_, args string) {
		lines = append(lines, args)
	}, funcr.Options{}))
	p := &aiApi.AIPlatform{ObjectMeta: metav1.ObjectMeta{
		Name: "platform", Namespace: "ai-pod", UID: types.UID("log-once-uid"), Generation: 1,
	}}

	assert.True(t, logFeatureConfiguration(ctx, p), "first reconcile after the operator starts")
	assert.False(t, logFeatureConfiguration(ctx, p), "same generation")
	p.Generation = 2
	assert.True(t, logFeatureConfiguration(ctx, p), "the spec changed")

	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], featuresLogMessage)
	assert.Contains(t, lines[0], `"generation"=1`)
	assert.Contains(t, lines[1], `"generation"=2`)
}
