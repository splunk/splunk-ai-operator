package ai_platform

import (
	"context"
	"strings"
	"testing"

	rayv1 "github.com/ray-project/kuberay/ray-operator/apis/ray/v1"
	kuberayutils "github.com/ray-project/kuberay/ray-operator/controllers/ray/utils"
	aiApi "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcileIngress_Disabled(t *testing.T) {
	ctx := context.Background()
	ns := "test-ns"
	platformName := "test-platform"

	instance := &aiApi.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{
			Name:      platformName,
			Namespace: ns,
		},
		Spec: aiApi.AIPlatformSpec{
			ObjectStorage: aiApi.ObjectStorageSpec{
				Path:   "s3://test-bucket/models",
				Region: "us-west-2",
			},
			// Ingress is nil (disabled by default)
		},
	}

	s := setupSchemeForTests()
	// Add networkingv1 to scheme (needed for delete operation)
	_ = networkingv1.AddToScheme(s)

	fc := fake.NewClientBuilder().WithScheme(s).WithObjects(instance).Build()
	recorder := record.NewFakeRecorder(10)
	r := &AIPlatformReconciler{Client: fc, Scheme: s, Recorder: recorder}

	// Reconcile with ingress disabled
	err := r.ReconcileIngress(ctx, instance)
	assert.NoError(t, err)

	// Verify no Ingress was created
	ingress := &networkingv1.Ingress{}
	err = fc.Get(ctx, types.NamespacedName{Name: platformName, Namespace: ns}, ingress)
	assert.Error(t, err, "Ingress should not exist when disabled")
}

func TestReconcileIngress_Enabled(t *testing.T) {
	ctx := context.Background()
	ns := "test-ns"
	platformName := "test-platform"

	instance := &aiApi.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{
			Name:      platformName,
			Namespace: ns,
			UID:       types.UID("test-uid"),
		},
		Spec: aiApi.AIPlatformSpec{
			ObjectStorage: aiApi.ObjectStorageSpec{
				Path:   "s3://test-bucket/models",
				Region: "us-west-2",
			},
			Ingress: &aiApi.IngressSpec{
				Enabled:   true,
				ClassName: "nginx",
				Hosts: []aiApi.IngressHost{
					{
						Host: "ai-test.example.com",
						Paths: []aiApi.IngressPath{
							{
								Path:     "/",
								PathType: "Prefix",
							},
						},
					},
				},
				TLS: []aiApi.IngressTLS{
					{
						Hosts:      []string{"ai-test.example.com"},
						SecretName: "ai-test-tls",
					},
				},
			},
		},
		Status: aiApi.AIPlatformStatus{
			RayServiceName:      "test-ray-service",
			VectorDbServiceName: "test-weaviate",
		},
	}

	s := setupSchemeForTests()
	// Add networkingv1 to scheme
	_ = networkingv1.AddToScheme(s)

	fc := fake.NewClientBuilder().WithScheme(s).WithObjects(instance).Build()
	recorder := record.NewFakeRecorder(10)
	r := &AIPlatformReconciler{Client: fc, Scheme: s, Recorder: recorder}

	// Reconcile with ingress enabled
	err := r.ReconcileIngress(ctx, instance)
	assert.NoError(t, err)

	// Verify Ingress was created
	ingress := &networkingv1.Ingress{}
	err = fc.Get(ctx, types.NamespacedName{Name: platformName, Namespace: ns}, ingress)
	assert.NoError(t, err, "Ingress should be created when enabled")

	// Verify Ingress configuration
	assert.Equal(t, "nginx", *ingress.Spec.IngressClassName)
	assert.Len(t, ingress.Spec.Rules, 1)
	assert.Equal(t, "ai-test.example.com", ingress.Spec.Rules[0].Host)
	assert.Len(t, ingress.Spec.Rules[0].HTTP.Paths, 1)
	assert.Equal(t, "/", ingress.Spec.Rules[0].HTTP.Paths[0].Path)
	assert.Equal(t, networkingv1.PathTypePrefix, *ingress.Spec.Rules[0].HTTP.Paths[0].PathType)

	// Verify TLS configuration
	assert.Len(t, ingress.Spec.TLS, 1)
	assert.Equal(t, []string{"ai-test.example.com"}, ingress.Spec.TLS[0].Hosts)
	assert.Equal(t, "ai-test-tls", ingress.Spec.TLS[0].SecretName)

	// Verify event was recorded
	select {
	case event := <-recorder.Events:
		assert.Contains(t, event, "IngressCreating")
	default:
		t.Error("Expected IngressCreating event to be recorded")
	}
}

func TestReconcileIngress_MultipleHosts(t *testing.T) {
	ctx := context.Background()
	ns := "test-ns"
	platformName := "test-platform"

	instance := &aiApi.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{
			Name:      platformName,
			Namespace: ns,
			UID:       types.UID("test-uid"),
		},
		Spec: aiApi.AIPlatformSpec{
			ObjectStorage: aiApi.ObjectStorageSpec{
				Path:   "s3://test-bucket/models",
				Region: "us-west-2",
			},
			Ingress: &aiApi.IngressSpec{
				Enabled:   true,
				ClassName: "nginx",
				Hosts: []aiApi.IngressHost{
					{
						Host: "ai-api.example.com",
						Paths: []aiApi.IngressPath{
							{
								Path:     "/",
								PathType: "Prefix",
							},
						},
					},
					{
						Host: "ai-dashboard.example.com",
						Paths: []aiApi.IngressPath{
							{
								Path:     "/dashboard",
								PathType: "Prefix",
							},
						},
					},
				},
			},
		},
		Status: aiApi.AIPlatformStatus{
			RayServiceName:      "test-ray-service",
			VectorDbServiceName: "test-weaviate",
		},
	}

	s := setupSchemeForTests()
	_ = networkingv1.AddToScheme(s)

	fc := fake.NewClientBuilder().WithScheme(s).WithObjects(instance).Build()
	recorder := record.NewFakeRecorder(10)
	r := &AIPlatformReconciler{Client: fc, Scheme: s, Recorder: recorder}

	// Reconcile
	err := r.ReconcileIngress(ctx, instance)
	assert.NoError(t, err)

	// Verify Ingress was created with multiple hosts
	ingress := &networkingv1.Ingress{}
	err = fc.Get(ctx, types.NamespacedName{Name: platformName, Namespace: ns}, ingress)
	assert.NoError(t, err)

	// The dashboard host has only the rejected /dashboard path, so it gets
	// no rule (SEC-CSP-LOGTRUST, CCF-18235).
	require.Len(t, ingress.Spec.Rules, 1)
	assert.Equal(t, "ai-api.example.com", ingress.Spec.Rules[0].Host)
	apiBackend := ingress.Spec.Rules[0].HTTP.Paths[0].Backend.Service
	assert.Equal(t, instance.Status.RayServiceName, apiBackend.Name)
	assert.Equal(t, int32(8000), apiBackend.Port.Number)

	rejected := drainRejectedPathEvents(recorder)
	require.Len(t, rejected, 1, "expected an IngressPathRejected event for /dashboard")
	assert.Contains(t, rejected[0], "/dashboard")
}

func drainRejectedPathEvents(recorder *record.FakeRecorder) []string {
	var out []string
	for {
		select {
		case ev := <-recorder.Events:
			if strings.Contains(ev, "IngressPathRejected") {
				out = append(out, ev)
			}
		default:
			return out
		}
	}
}

func TestReconcileIngress_RejectsTrustedAccessPaths(t *testing.T) {
	ctx := context.Background()
	instance := &aiApi.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{Name: "test-platform", Namespace: "test-ns", UID: types.UID("test-uid")},
		Spec: aiApi.AIPlatformSpec{
			Ingress: &aiApi.IngressSpec{
				Enabled: true,
				Hosts: []aiApi.IngressHost{{
					Host: "ai.example.com",
					Paths: []aiApi.IngressPath{
						{Path: "/", PathType: "Prefix"},
						{Path: "/dashboard/*", PathType: "Prefix"},
						{Path: "/weaviate", PathType: "Prefix"},
					},
				}},
			},
		},
		Status: aiApi.AIPlatformStatus{RayServiceName: "test-ray-service", VectorDbServiceName: "test-weaviate"},
	}
	s := setupSchemeForTestsWithIngress()
	fc := fake.NewClientBuilder().WithScheme(s).WithObjects(instance).Build()
	recorder := record.NewFakeRecorder(10)
	r := &AIPlatformReconciler{Client: fc, Scheme: s, Recorder: recorder}

	require.NoError(t, r.ReconcileIngress(ctx, instance))

	ingress := &networkingv1.Ingress{}
	require.NoError(t, fc.Get(ctx, types.NamespacedName{Name: "test-platform", Namespace: "test-ns"}, ingress))
	require.Len(t, ingress.Spec.Rules, 1)
	paths := ingress.Spec.Rules[0].HTTP.Paths
	require.Len(t, paths, 1, "only the Ray Serve path may remain")
	assert.Equal(t, "/", paths[0].Path)
	assert.Equal(t, int32(8000), paths[0].Backend.Service.Port.Number)
	for _, p := range paths {
		assert.NotEqual(t, "test-weaviate", p.Backend.Service.Name)
		assert.NotEqual(t, int32(8265), p.Backend.Service.Port.Number)
	}
	assert.Len(t, drainRejectedPathEvents(recorder), 2, "one warning event per rejected path")
}

func TestReconcileIngress_OnlyRejectedPathsDeletesIngress(t *testing.T) {
	ctx := context.Background()
	instance := &aiApi.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{Name: "test-platform", Namespace: "test-ns", UID: types.UID("test-uid")},
		Spec: aiApi.AIPlatformSpec{
			Ingress: &aiApi.IngressSpec{
				Enabled: true,
				Hosts: []aiApi.IngressHost{{
					Host:  "dashboard.example.com",
					Paths: []aiApi.IngressPath{{Path: "/dashboard", PathType: "Prefix"}},
				}},
			},
		},
		Status: aiApi.AIPlatformStatus{RayServiceName: "test-ray-service"},
	}
	// An Ingress from an earlier release still routes /dashboard to 8265.
	old := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "test-platform", Namespace: "test-ns"}}
	s := setupSchemeForTestsWithIngress()
	fc := fake.NewClientBuilder().WithScheme(s).WithObjects(instance, old).Build()
	r := &AIPlatformReconciler{Client: fc, Scheme: s, Recorder: record.NewFakeRecorder(10)}

	require.NoError(t, r.ReconcileIngress(ctx, instance))

	err := fc.Get(ctx, types.NamespacedName{Name: "test-platform", Namespace: "test-ns"}, &networkingv1.Ingress{})
	assert.True(t, apierrors.IsNotFound(err), "an Ingress with only rejected paths must be removed")
}

func TestIsTrustedAccessIngressPath(t *testing.T) {
	for path, want := range map[string]bool{
		"/dashboard": true, "/dashboard/": true, "/dashboard/*": true,
		"/weaviate": true, "/weaviate/*": true,
		"/": false, "/v1": false, "/dashboards": false, "/api/dashboard": false,
	} {
		assert.Equal(t, want, isTrustedAccessIngressPath(path), path)
	}
}

func TestReconcileIngress_CleanInstallDerivesNormalizedRayServiceName(t *testing.T) {
	ctx := context.Background()
	ns := "test-ns"
	// Long enough that "<name>-head-svc" would be truncated by KubeRay's CheckName.
	platformName := "a-very-long-aiplatform-name-that-exceeds-limit"

	instance := &aiApi.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{
			Name:      platformName,
			Namespace: ns,
			UID:       types.UID("test-uid"),
		},
		Spec: aiApi.AIPlatformSpec{
			ObjectStorage: aiApi.ObjectStorageSpec{
				Path:   "s3://test-bucket/models",
				Region: "us-west-2",
			},
			Ingress: &aiApi.IngressSpec{
				Enabled:   true,
				ClassName: "nginx",
				Hosts: []aiApi.IngressHost{
					{
						Host: "ai-api.example.com",
						Paths: []aiApi.IngressPath{
							{Path: "/", PathType: "Prefix"},
						},
					},
				},
			},
		},
		// Status.RayServiceName intentionally left empty (clean install).
	}

	s := setupSchemeForTests()
	_ = networkingv1.AddToScheme(s)

	fc := fake.NewClientBuilder().WithScheme(s).WithObjects(instance).Build()
	recorder := record.NewFakeRecorder(10)
	r := &AIPlatformReconciler{Client: fc, Scheme: s, Recorder: recorder}

	err := r.ReconcileIngress(ctx, instance)
	require.NoError(t, err)

	ingress := &networkingv1.Ingress{}
	err = fc.Get(ctx, types.NamespacedName{Name: platformName, Namespace: ns}, ingress)
	require.NoError(t, err)

	wantName, err := kuberayutils.GenerateHeadServiceName(kuberayutils.RayServiceCRD, rayv1.RayClusterSpec{}, platformName)
	require.NoError(t, err)

	require.Len(t, ingress.Spec.Rules, 1)
	require.Len(t, ingress.Spec.Rules[0].HTTP.Paths, 1)
	assert.Equal(t, wantName, ingress.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name)
}

func TestUpdateIngressStatus_NotEnabled(t *testing.T) {
	ctx := context.Background()
	ns := "test-ns"
	platformName := "test-platform"

	instance := &aiApi.AIPlatform{
		ObjectMeta: metav1.ObjectMeta{
			Name:      platformName,
			Namespace: ns,
		},
		Spec: aiApi.AIPlatformSpec{
			ObjectStorage: aiApi.ObjectStorageSpec{
				Path:   "s3://test-bucket/models",
				Region: "us-west-2",
			},
			// Ingress disabled
		},
		Status: aiApi.AIPlatformStatus{
			Conditions: []metav1.Condition{
				{
					Type:   "IngressReady",
					Status: metav1.ConditionTrue,
				},
			},
		},
	}

	s := setupSchemeForTests()
	fc := fake.NewClientBuilder().WithScheme(s).WithObjects(instance).Build()
	recorder := record.NewFakeRecorder(10)
	r := &AIPlatformReconciler{Client: fc, Scheme: s, Recorder: recorder}

	// Update status with ingress disabled
	err := r.UpdateIngressStatus(ctx, instance)
	assert.NoError(t, err)

	// Verify IngressReady condition was removed
	hasIngressCondition := false
	for _, cond := range instance.Status.Conditions {
		if cond.Type == "IngressReady" {
			hasIngressCondition = true
		}
	}
	assert.False(t, hasIngressCondition, "IngressReady condition should be removed when Ingress is disabled")
}

func TestParsePathType(t *testing.T) {
	tests := []struct {
		input    string
		expected networkingv1.PathType
	}{
		{"Exact", networkingv1.PathTypeExact},
		{"Prefix", networkingv1.PathTypePrefix},
		{"ImplementationSpecific", networkingv1.PathTypeImplementationSpecific},
		{"invalid", networkingv1.PathTypePrefix}, // Default
		{"", networkingv1.PathTypePrefix},        // Default
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parsePathType(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func setupSchemeForTestsWithIngress() *runtime.Scheme {
	s := setupSchemeForTests()
	_ = networkingv1.AddToScheme(s)
	return s
}
