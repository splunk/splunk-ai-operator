package slim

import (
	"context"
	"errors"
	"testing"
	"time"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	common "github.com/splunk/splunk-ai-operator/pkg/ai/features/common"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

// ownedSlimChild returns the SLIM AIService the platform "lp" generates, controlled by
// the platform with UID "platform".
func ownedSlimChild() *aiv1.AIService {
	slim := slimService("")
	controller := true
	slim.OwnerReferences = []metav1.OwnerReference{{
		APIVersion: aiv1.GroupVersion.String(), Kind: "AIPlatform", Name: "lp", UID: "platform", Controller: &controller,
	}}
	return slim
}

func platformWith(uid types.UID, features ...aiv1.FeatureSpec) *aiv1.AIPlatform {
	p := slimPlatform(aiv1.AIPlatformProfileCPUOnly, false)
	p.UID = uid
	p.Spec.Features = features
	return p
}

// MPR-288: the platform's change can reach SLIM before the child has a deletion
// timestamp. Such a child must not run a stage, write status or record an event.
func TestSlimReconcileLeavesARemovedChildToItsPlatform(t *testing.T) {
	t.Setenv("RELATED_IMAGE_SLIM_API", "docker.io/splunk/slim:test")
	runtimeFeature := aiv1.FeatureSpec{Name: "agentruntime", Provider: "mltk"}
	deleting := platformWith("platform", aiv1.FeatureSpec{Name: "slim"}, runtimeFeature)
	now := metav1.NewTime(time.Now())
	deleting.DeletionTimestamp = &now
	deleting.Finalizers = []string{"test.splunk.com/keep"}

	cases := map[string][]client.Object{
		"platform deleted":                      nil,
		"platform replaced under the same name": {platformWith("another-platform", aiv1.FeatureSpec{Name: "slim"}, runtimeFeature)},
		"platform being deleted":                {deleting},
		"feature removed from the platform":     {platformWith("platform", runtimeFeature)},
		"all features removed":                  {platformWith("platform")},
	}
	for name, objs := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			scheme := buildTestScheme(t)
			slim := ownedSlimChild()
			c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(slim).
				WithObjects(append(objs, slim)...).Build()
			recorder := record.NewFakeRecorder(10)
			r := &SlimReconciler{Client: c, Scheme: scheme, Recorder: recorder}

			live := &aiv1.AIService{}
			require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(slim), live))
			err := r.Reconcile(ctx, live)
			require.ErrorIs(t, err, common.ErrRemovedByOwner)

			stored := &aiv1.AIService{}
			require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(slim), stored))
			require.Equal(t, live.ResourceVersion, stored.ResourceVersion, "no status write")
			require.Empty(t, stored.Status.Conditions)
			var deployments appsv1.DeploymentList
			require.NoError(t, c.List(ctx, &deployments))
			require.Empty(t, deployments.Items)
			var configMaps corev1.ConfigMapList
			require.NoError(t, c.List(ctx, &configMaps))
			require.Empty(t, configMaps.Items)
			require.Empty(t, recorder.Events)
		})
	}
}

func TestSlimRemovedByPlatformKeepsLiveAndStandaloneServices(t *testing.T) {
	ctx := context.Background()
	scheme := buildTestScheme(t)
	runtimeFeature := aiv1.FeatureSpec{Name: "agentruntime", Provider: "mltk"}

	t.Run("platform declares slim", func(t *testing.T) {
		c := fake.NewClientBuilder().WithScheme(scheme).
			WithObjects(platformWith("platform", aiv1.FeatureSpec{Name: "slim"}, runtimeFeature)).Build()
		removed, err := (&SlimReconciler{Client: c, Scheme: scheme}).removedByPlatform(ctx, ownedSlimChild())
		require.NoError(t, err)
		require.False(t, removed)
	})
	t.Run("no AIPlatform controller", func(t *testing.T) {
		c := fake.NewClientBuilder().WithScheme(scheme).Build()
		removed, err := (&SlimReconciler{Client: c, Scheme: scheme}).removedByPlatform(ctx, slimService(""))
		require.NoError(t, err)
		require.False(t, removed)
	})
	t.Run("API read failure is surfaced, not treated as removal", func(t *testing.T) {
		unavailable := errors.New("API unavailable")
		c := fake.NewClientBuilder().WithScheme(scheme).
			WithObjects(platformWith("platform", aiv1.FeatureSpec{Name: "slim"})).
			WithInterceptorFuncs(interceptor.Funcs{
				Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
					if _, ok := obj.(*aiv1.AIPlatform); ok {
						return unavailable
					}
					return c.Get(ctx, key, obj, opts...)
				},
			}).Build()
		removed, err := (&SlimReconciler{Client: c, Scheme: scheme}).removedByPlatform(ctx, ownedSlimChild())
		require.ErrorIs(t, err, unavailable)
		require.NotErrorIs(t, err, common.ErrRemovedByOwner)
		require.False(t, removed)
	})
}
