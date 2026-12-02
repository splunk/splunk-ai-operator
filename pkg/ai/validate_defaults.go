/*
File: controllers/validate.go
*/
package ai_platform

import (
	"context"
	"fmt"
	"os"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/validation/field"
	//"k8s.io/apimachinery/pkg/api/resource"
	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	splunkutils "github.com/splunk/splunk-ai-operator/pkg/splunkutils"
)

// Validate checks required fields and backfills defaults on the AIPlatform spec.
func (r *AIPlatformReconciler) validate(ctx context.Context, p *aiApi.AIPlatform) error {
	// Reject an unknown profile or settings that contradict it, even when the
	// CR was applied without the admission webhook.
	if errs := p.Spec.ValidateProfile(field.NewPath("spec")); len(errs) > 0 {
		return fmt.Errorf("invalid AIPlatform profile configuration: %w", errs.ToAggregate())
	}
	// Required volume paths
	if p.Spec.ObjectStorage.Path == "" {
		return fmt.Errorf("object storage is required")
	}
	if p.Spec.CPUSchedulingSpec == nil {
		p.Spec.CPUSchedulingSpec = &aiApi.SchedulingSpec{
			NodeSelector: map[string]string{},
			Tolerations:  []corev1.Toleration{},
			Affinity:     &corev1.Affinity{},
		}
	}
	if p.Spec.GPUSchedulingSpec == nil {
		p.Spec.GPUSchedulingSpec = &aiApi.SchedulingSpec{
			NodeSelector: map[string]string{},
			Tolerations:  []corev1.Toleration{},
			Affinity:     &corev1.Affinity{},
		}
	}

	sc := &p.Spec.SplunkConfiguration
	if sc.Endpoint == "" &&
		sc.HECEndpoint == "" &&
		sc.SplunkCustomResourceRef.Name == "" &&
		sc.SecretRef.Name == "" &&
		sc.VaultFilePath == "" {
		r.Recorder.Event(p, corev1.EventTypeWarning, "SplunkConfigMissing",
			"Splunk configuration is missing; assuming no telemetry")
		return nil
	}

	var resolver splunkutils.SplunkSecretResolver
	// Resolve the management endpoint for JWT validation regardless of whether
	// this platform exports telemetry.
	if p.Spec.Sidecars.Otel {
		// Kubernetes resolves the collector's Secret key in the pod namespace.
		if key := splunkutils.HECSecretKey(p.Namespace, sc.SecretRef); key.Namespace != p.Namespace {
			return fmt.Errorf("splunkConfiguration.secretRef.namespace must match the AIPlatform namespace when sidecars.otel is enabled")
		}
		if sc.SecretSource == aiApi.SecretSourceVault {
			resolver = &splunkutils.VaultFileResolver{}
		} else {
			resolver = &splunkutils.KubernetesSecretResolver{Client: r.Client}
		}
	}

	return splunkutils.ValidateAndEnrichSplunkConfig(
		ctx,
		r.Client,
		p.Namespace,
		p.Spec.ClusterDomain,
		sc,
		resolver,
	)
}

func SetImageRegistry(key, defaultValue string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultValue
}
