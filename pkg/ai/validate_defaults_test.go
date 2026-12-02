package ai_platform

import (
	"context"
	"os"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	splunkutils "github.com/splunk/splunk-ai-operator/pkg/splunkutils"
)

//
// --- Utility: Fake Client + Patch Mechanism ---
//

// Save original for restoration after test
var originalValidateAndEnrichSplunkConfig = splunkutils.ValidateAndEnrichSplunkConfig

// Helper to temporarily replace ValidateAndEnrichSplunkConfig in tests
func patchValidateAndEnrich(f func(
	ctx context.Context,
	c client.Client,
	namespace, clusterDomain string,
	config *aiApi.SplunkConfigurationSpec,
	resolver splunkutils.SplunkSecretResolver,
) error) {
	splunkutils.ValidateAndEnrichSplunkConfig = f
}

// Restore original ValidateAndEnrichSplunkConfig after test
func restoreValidateAndEnrich() {
	splunkutils.ValidateAndEnrichSplunkConfig = originalValidateAndEnrichSplunkConfig
}

// Create a reconciler with a controller-runtime fake client and a fake event
// recorder. The recorder is required because validate() now emits a
// SplunkConfigMissing event when Splunk is disabled (empty config).
func newFakeReconciler() *AIPlatformReconciler {
	fakeClient := fake.NewClientBuilder().Build()
	return &AIPlatformReconciler{Client: fakeClient, Recorder: record.NewFakeRecorder(10)}
}

//
// --- Tests for validate() ---
//

// 1️⃣ Test required field validation
func TestValidate_ObjectStoragePathRequired(t *testing.T) {
	r := newFakeReconciler()
	p := &aiApi.AIPlatform{
		Spec: aiApi.AIPlatformSpec{
			ObjectStorage:       aiApi.ObjectStorageSpec{Path: ""}, // missing path
			SplunkConfiguration: aiApi.SplunkConfigurationSpec{},
		},
	}

	err := r.validate(context.Background(), p)

	assert.Error(t, err, "expected error when ObjectStorage.Path is missing")
	assert.Contains(t, err.Error(), "object storage is required")
}

// 2️⃣ Test defaulting behavior for nil SchedulingSpecs
func TestValidate_DefaultsSchedulingSpecs(t *testing.T) {
	r := newFakeReconciler()
	p := &aiApi.AIPlatform{
		Spec: aiApi.AIPlatformSpec{
			ObjectStorage: aiApi.ObjectStorageSpec{Path: "/data"},
			// CPUSchedulingSpec and GPUSchedulingSpec are nil → should be defaulted
			SplunkConfiguration: aiApi.SplunkConfigurationSpec{Endpoint: "https://splunk:8088"},
		},
	}

	// Patch ValidateAndEnrichSplunkConfig → no-op (pretend success)
	patchValidateAndEnrich(func(
		ctx context.Context,
		c client.Client,
		namespace, clusterDomain string,
		config *aiApi.SplunkConfigurationSpec,
		resolver splunkutils.SplunkSecretResolver,
	) error {
		return nil
	})
	defer restoreValidateAndEnrich()

	err := r.validate(context.Background(), p)
	require.NoError(t, err)

	// ✅ Defaults should be backfilled
	require.NotNil(t, p.Spec.CPUSchedulingSpec, "CPUSchedulingSpec should be populated")
	require.NotNil(t, p.Spec.GPUSchedulingSpec, "GPUSchedulingSpec should be populated")

	assert.Empty(t, p.Spec.CPUSchedulingSpec.NodeSelector, "NodeSelector should be empty by default")
	assert.Empty(t, p.Spec.GPUSchedulingSpec.NodeSelector, "NodeSelector should be empty by default")

	assert.NotNil(t, p.Spec.CPUSchedulingSpec.Affinity, "Affinity should default to a non-nil struct")
	assert.NotNil(t, p.Spec.GPUSchedulingSpec.Affinity, "Affinity should default to a non-nil struct")
}

// 3️⃣ Table-driven test for resolver selection (Vault/K8s/Default)
func TestValidate_ResolverSelection(t *testing.T) {
	r := newFakeReconciler()

	tests := []struct {
		name         string
		profile      aiApi.AIPlatformProfile
		otel         bool
		secretSource aiApi.SecretSourceType
		secretRef    corev1.SecretReference
		expectVault  bool
		expectK8s    bool
		wantError    string
	}{
		{name: "Vault resolver", otel: true, secretSource: aiApi.SecretSourceVault, expectVault: true},
		{name: "Kubernetes resolver", otel: true, secretSource: aiApi.SecretSourceKubernetes, expectK8s: true},
		{name: "Default source uses Kubernetes", otel: true, expectK8s: true},
		{name: "Fullfeature issuer without telemetry", profile: aiApi.AIPlatformProfileFullFeature, secretSource: aiApi.SecretSourceVault},
		{
			name:      "CPU-only issuer with an unused cross-namespace HEC reference",
			profile:   aiApi.AIPlatformProfileCPUOnly,
			secretRef: corev1.SecretReference{Namespace: "telemetry", Name: "splunk-hec"},
		},
		{
			name:      "OTel collector cannot use a cross-namespace HEC reference",
			otel:      true,
			secretRef: corev1.SecretReference{Namespace: "telemetry", Name: "splunk-hec"},
			wantError: "secretRef.namespace must match the AIPlatform namespace",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &aiApi.AIPlatform{
				ObjectMeta: metav1.ObjectMeta{Namespace: "workload"},
				Spec: aiApi.AIPlatformSpec{
					Profile:       tt.profile,
					Sidecars:      aiApi.SidecarSpec{Otel: tt.otel},
					ObjectStorage: aiApi.ObjectStorageSpec{Path: "/data"},
					SplunkConfiguration: aiApi.SplunkConfigurationSpec{
						// Endpoint set so we exercise the enrich path (resolver
						// selection), not the empty-config skip branch.
						Endpoint:     "https://splunk:8088",
						SecretSource: tt.secretSource,
						SecretRef:    tt.secretRef,
					},
				},
			}

			called := false
			patchValidateAndEnrich(func(
				ctx context.Context,
				c client.Client,
				namespace, clusterDomain string,
				config *aiApi.SplunkConfigurationSpec,
				resolver splunkutils.SplunkSecretResolver,
			) error {
				called = true
				_, isVault := resolver.(*splunkutils.VaultFileResolver)
				_, isK8s := resolver.(*splunkutils.KubernetesSecretResolver)
				assert.Equal(t, tt.expectVault, isVault)
				assert.Equal(t, tt.expectK8s, isK8s)
				if !tt.otel {
					assert.Nil(t, resolver, "issuer resolution must not resolve HEC credentials when telemetry is disabled")
				}
				return nil
			})
			defer restoreValidateAndEnrich()

			err := r.validate(context.Background(), p)
			if tt.wantError != "" {
				require.ErrorContains(t, err, tt.wantError)
				assert.False(t, called, "platform must reject the reference before resolving HEC credentials")
				return
			}
			require.NoError(t, err)
			assert.True(t, called, "configured issuer must still be processed")
		})
	}
}

// 4️⃣ Test error propagation from ValidateAndEnrichSplunkConfig
func TestValidate_PropagatesErrorFromValidateAndEnrich(t *testing.T) {
	r := newFakeReconciler()
	p := &aiApi.AIPlatform{
		Spec: aiApi.AIPlatformSpec{
			ObjectStorage:       aiApi.ObjectStorageSpec{Path: "/data"},
			SplunkConfiguration: aiApi.SplunkConfigurationSpec{},
		},
	}

	p.Spec.SplunkConfiguration.Endpoint = "https://splunk:8088"

	expectedErr := assert.AnError
	patchValidateAndEnrich(func(
		ctx context.Context,
		c client.Client,
		namespace, clusterDomain string,
		config *aiApi.SplunkConfigurationSpec,
		resolver splunkutils.SplunkSecretResolver,
	) error {
		return expectedErr
	})
	defer restoreValidateAndEnrich()

	err := r.validate(context.Background(), p)
	assert.Error(t, err)
	assert.Equal(t, expectedErr, err, "should propagate the error from ValidateAndEnrichSplunkConfig")
}

// 5️⃣ Empty Splunk config ⇒ skip enrichment (Splunk disabled), no error.
func TestValidate_SkipsEnrichWhenSplunkConfigEmpty(t *testing.T) {
	r := newFakeReconciler()
	p := &aiApi.AIPlatform{
		Spec: aiApi.AIPlatformSpec{
			ObjectStorage:       aiApi.ObjectStorageSpec{Path: "/data"},
			SplunkConfiguration: aiApi.SplunkConfigurationSpec{}, // both empty ⇒ disabled
		},
	}

	called := false
	patchValidateAndEnrich(func(
		ctx context.Context,
		c client.Client,
		namespace, clusterDomain string,
		config *aiApi.SplunkConfigurationSpec,
		resolver splunkutils.SplunkSecretResolver,
	) error {
		called = true
		return nil
	})
	defer restoreValidateAndEnrich()

	err := r.validate(context.Background(), p)
	require.NoError(t, err, "empty Splunk config should not error")
	assert.False(t, called, "ValidateAndEnrichSplunkConfig must not be called when Splunk is disabled")

	// Scheduling defaults still applied before the skip branch.
	require.NotNil(t, p.Spec.CPUSchedulingSpec)
	require.NotNil(t, p.Spec.GPUSchedulingSpec)

	// A SplunkConfigMissing warning event should have been emitted.
	rec := r.Recorder.(*record.FakeRecorder)
	select {
	case ev := <-rec.Events:
		assert.Contains(t, ev, "SplunkConfigMissing")
	default:
		t.Fatal("expected a SplunkConfigMissing event")
	}
}

//
// --- Tests for SetImageRegistry() ---
//

func TestSetImageRegistry_ReturnsEnvValue(t *testing.T) {
	const key = "TEST_IMAGE_REGISTRY"
	const envVal = "my.registry.io"
	const defaultVal = "default.registry.io"

	// Set env var for this test
	require.NoError(t, os.Setenv(key, envVal))
	defer os.Unsetenv(key)

	val := SetImageRegistry(key, defaultVal)
	assert.Equal(t, envVal, val, "should return env var value if set")
}

func TestSetImageRegistry_ReturnsDefaultValue(t *testing.T) {
	const key = "TEST_IMAGE_REGISTRY"
	const defaultVal = "default.registry.io"

	// Ensure env var is unset
	os.Unsetenv(key)

	val := SetImageRegistry(key, defaultVal)
	assert.Equal(t, defaultVal, val, "should return default value if env var not set")
}

// The operator rejects an unknown or contradictory profile even when the CR
// was applied without the admission webhook.
func TestValidate_Profile(t *testing.T) {
	base := func(profile aiApi.AIPlatformProfile) *aiApi.AIPlatform {
		return &aiApi.AIPlatform{Spec: aiApi.AIPlatformSpec{
			Profile:       profile,
			ObjectStorage: aiApi.ObjectStorageSpec{Path: "s3://bucket"},
		}}
	}
	for _, profile := range []aiApi.AIPlatformProfile{"", "full", "fullfeature", "cpuOnly"} {
		require.NoError(t, newFakeReconciler().validate(context.Background(), base(profile)), "profile %q", profile)
	}

	err := newFakeReconciler().validate(context.Background(), base("gpu"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.profile")

	p := base(aiApi.AIPlatformProfileCPUOnly)
	p.Spec.GpuInstanceType = "g6.24xlarge"
	err = newFakeReconciler().validate(context.Background(), p)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.gpuInstanceType")
}

// status.profile publishes the resolved profile, including when reconcile stops
// at validation, so it is observable without re-deriving the compatibility rule.
func TestReconcile_PublishesResolvedProfileInStatus(t *testing.T) {
	cases := []struct {
		name    string
		profile aiApi.AIPlatformProfile
		mutate  func(*aiApi.AIPlatform)
		want    aiApi.AIPlatformProfile
	}{
		{"cpuOnly rejected at validation", aiApi.AIPlatformProfileCPUOnly, func(p *aiApi.AIPlatform) { p.Spec.GpuInstanceType = "g6" }, aiApi.AIPlatformProfileCPUOnly},
		{"omitted resolves to fullfeature", "", func(p *aiApi.AIPlatform) { p.Spec.ObjectStorage.Path = "" }, aiApi.AIPlatformProfileFullFeature},
		{"legacy full resolves to fullfeature", aiApi.AIPlatformProfileLegacyFull, func(p *aiApi.AIPlatform) { p.Spec.ObjectStorage.Path = "" }, aiApi.AIPlatformProfileFullFeature},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			require.NoError(t, aiApi.AddToScheme(scheme))
			p := &aiApi.AIPlatform{
				ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "ns"},
				Spec: aiApi.AIPlatformSpec{
					Profile:       tc.profile,
					ObjectStorage: aiApi.ObjectStorageSpec{Path: "s3://bucket"},
				},
			}
			tc.mutate(p)
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(p).WithStatusSubresource(&aiApi.AIPlatform{}).Build()
			r := New(p.DeepCopy(), c, scheme, record.NewFakeRecorder(10))

			_, err := r.Reconcile(context.Background(), p.DeepCopy())
			require.Error(t, err, "validation must stop the reconcile")

			var got aiApi.AIPlatform
			require.NoError(t, c.Get(context.Background(), client.ObjectKeyFromObject(p), &got))
			assert.Equal(t, tc.want, got.Status.Profile)
		})
	}
}
