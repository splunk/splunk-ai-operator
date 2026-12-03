package raybuilder

import (
	"testing"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
)

func TestRayPodTemplatesDisableVendorTelemetry(t *testing.T) {
	builder := &Builder{ai: &aiv1.AIPlatform{Spec: aiv1.AIPlatformSpec{
		CPUSchedulingSpec: &aiv1.SchedulingSpec{},
		GPUSchedulingSpec: &aiv1.SchedulingSpec{},
		WorkerGroupConfig: &aiv1.WorkerGroupConfig{},
	}}}

	defaults := map[string]string{
		"RAY_USAGE_STATS_ENABLED": "0",
		"VLLM_NO_USAGE_STATS":     "1",
		"DO_NOT_TRACK":            "1",
	}
	head := builder.makeHeadTemplate()
	worker := builder.makeWorkerTemplate(InstanceDetail{})
	for _, template := range []corev1.PodTemplateSpec{head, worker} {
		container := template.Spec.Containers[0]
		assert.Subset(t, telemetryTestEnv(container), defaults, "%s telemetry settings", container.Name)
	}

	override := builder.makeWorkerTemplate(InstanceDetail{Env: map[string]string{"VLLM_NO_USAGE_STATS": "0"}})
	defaults["VLLM_NO_USAGE_STATS"] = "0"
	assert.Subset(t, telemetryTestEnv(override.Spec.Containers[0]), defaults)
}

func telemetryTestEnv(container corev1.Container) map[string]string {
	values := make(map[string]string, len(container.Env))
	for _, env := range container.Env {
		values[env.Name] = env.Value
	}
	return values
}
