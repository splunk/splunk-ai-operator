package raybuilder

import (
	"testing"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func rayContainerEnv(template corev1.PodTemplateSpec) map[string]string {
	env := map[string]string{}
	for _, e := range template.Spec.Containers[0].Env {
		env[e.Name] = e.Value
	}
	return env
}

// PSB SEC-OFF-DEFT-5 FR1.1 (CCF-18273): the Ray and vLLM processes must not
// send vendor usage telemetry by default.
func TestRayPodTemplatesDisableVendorTelemetry(t *testing.T) {
	t.Setenv("RELATED_IMAGE_RAY_HEAD", "rayproject/ray:latest")
	t.Setenv("RELATED_IMAGE_RAY_WORKER", "rayproject/ray:latest")

	s := scheme.Scheme
	_ = aiv1.AddToScheme(s)

	platform := &aiv1.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{Name: "test-platform", Namespace: "default"},
		Spec: aiv1.AIPlatformSpec{
			DefaultAcceleratorType: "L40S",
			CPUSchedulingSpec:      &aiv1.SchedulingSpec{},
			GPUSchedulingSpec:      &aiv1.SchedulingSpec{},
			WorkerGroupConfig:      &aiv1.WorkerGroupConfig{},
		},
	}
	builder := New(platform, fake.NewClientBuilder().WithScheme(s).Build(), s, record.NewFakeRecorder(10))

	worker := InstanceDetail{
		Tier:       "tier-1",
		GPUsPerPod: 1,
		Resources: corev1.ResourceRequirements{
			Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("4")},
		},
	}

	want := map[string]string{
		"RAY_USAGE_STATS_ENABLED": "0",
		"VLLM_NO_USAGE_STATS":     "1",
		"DO_NOT_TRACK":            "1",
	}
	templates := map[string]corev1.PodTemplateSpec{
		"head":   builder.makeHeadTemplate(),
		"worker": builder.makeWorkerTemplate(worker),
	}
	for name, template := range templates {
		t.Run(name, func(t *testing.T) {
			env := rayContainerEnv(template)
			for key, value := range want {
				assert.Equal(t, value, env[key], "%s in the %s container", key, name)
			}
		})
	}

	t.Run("an instance env setting overrides the default", func(t *testing.T) {
		worker.Env = map[string]string{"VLLM_NO_USAGE_STATS": "0"}
		env := rayContainerEnv(builder.makeWorkerTemplate(worker))
		assert.Equal(t, "0", env["VLLM_NO_USAGE_STATS"])
		assert.Equal(t, "0", env["RAY_USAGE_STATS_ENABLED"])
		assert.Equal(t, "1", env["DO_NOT_TRACK"])
	})
}
