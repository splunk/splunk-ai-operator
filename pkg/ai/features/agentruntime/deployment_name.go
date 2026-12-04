package agentruntime

import (
	"context"
	"strings"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	runtimeDeploymentSuffix = "-agentruntime-deployment"
	// Reserve two separators, up to ten ReplicaSet hash characters, and the
	// five-character Pod suffix within Kubernetes' 63-character generated name.
	maxRuntimeDeploymentNameLength = maxDNSLabelLength - 17
)

// DeploymentName returns the name to use for a new AgentRuntime Deployment.
func DeploymentName(aiServiceName string) string {
	name := legacyRuntimeDeploymentName(aiServiceName)
	if len(name) <= maxRuntimeDeploymentNameLength && !strings.ContainsRune(name, '.') {
		return name
	}

	hash := "-" + shortHash(name)
	available := maxRuntimeDeploymentNameLength - len(hash) - len(runtimeDeploymentSuffix)
	prefix := strings.ReplaceAll(aiServiceName[:min(len(aiServiceName), available)], ".", "-")
	return strings.TrimRight(prefix, "-") + hash + runtimeDeploymentSuffix
}

func legacyRuntimeDeploymentName(aiServiceName string) string {
	return aiServiceName + runtimeDeploymentSuffix
}

// getRuntimeDeployment also finds existing Deployments created before names
// were shortened. Keeping their identity avoids creating overlapping workloads.
func getRuntimeDeployment(ctx context.Context, reader client.Reader, ai *aiv1.AIService) (*appsv1.Deployment, error) {
	key := client.ObjectKey{Namespace: ai.Namespace, Name: DeploymentName(ai.Name)}
	deployment := &appsv1.Deployment{}
	err := reader.Get(ctx, key, deployment)
	legacyName := legacyRuntimeDeploymentName(ai.Name)
	if !apierrors.IsNotFound(err) || key.Name == legacyName || len(legacyName) > validation.DNS1123SubdomainMaxLength {
		return deployment, err
	}
	key.Name = legacyName
	return deployment, reader.Get(ctx, key, deployment)
}
