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
)

func TestLogFeatureConfiguration_OncePerGeneration(t *testing.T) {
	p := &aiApi.AIPlatform{ObjectMeta: metav1.ObjectMeta{UID: "feature-log-test", Generation: 1}}
	p.Spec.Features = []aiApi.FeatureSpec{{Name: "saia", Version: "1.1.0"}}
	t.Cleanup(func() { loggedFeatureGenerations.Delete(p.UID) })

	var lines []string
	ctx := logr.NewContext(context.Background(), funcr.New(func(_, args string) {
		lines = append(lines, args)
	}, funcr.Options{}))

	logFeatureConfiguration(ctx, p)
	logFeatureConfiguration(ctx, p)
	p.Generation++
	logFeatureConfiguration(ctx, p)

	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], featuresLogMessage)
	assert.Contains(t, lines[0], `"generation"=1`)
	assert.Contains(t, lines[0], `"features"=["saia 1.1.0"]`)
	assert.Contains(t, lines[0], `"vendorTelemetryDefault"="off"`)
	assert.Contains(t, lines[0], `"weaviateProfilerDefault"="off"`)
	assert.Contains(t, lines[1], `"generation"=2`)
}
