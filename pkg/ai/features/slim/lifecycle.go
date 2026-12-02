package slim

import (
	"context"
	"fmt"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// removedByPlatform reports whether this SLIM AIService is a generated child that
// its AIPlatform no longer wants: the platform is gone, replaced (another UID),
// being deleted, or no longer declares the feature. The platform prunes such a
// child, or garbage collection removes it, but the parent's change can reach this
// reconciler before the child has a deletion timestamp (MPR-288). Features match
// by name and provider, as for the AgentRuntime (MPR-284) and the upgrade preflight.
// An AIService without an AIPlatform controller is reconciled as before.
func (r *SlimReconciler) removedByPlatform(ctx context.Context, ai *aiv1.AIService) (bool, error) {
	owner := metav1.GetControllerOf(ai)
	if owner == nil || owner.APIVersion != aiv1.GroupVersion.String() || owner.Kind != "AIPlatform" {
		return false, nil
	}
	var platform aiv1.AIPlatform
	if err := r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: owner.Name}, &platform); err != nil {
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("read the owning AIPlatform: %w", err)
	}
	if platform.UID != owner.UID || !platform.DeletionTimestamp.IsZero() {
		return true, nil
	}
	for _, feature := range platform.Spec.Features {
		if feature.Name == ai.Spec.Feature.Name && feature.Provider == ai.Spec.Feature.Provider {
			return false, nil
		}
	}
	return true, nil
}
