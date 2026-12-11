package agentruntime

import (
	"context"
	"crypto/x509"
	"slices"
	"strings"

	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	checkpointCAAnnotation = "ai.splunk.com/checkpoint-ca-secret"
	checkpointCAVolume     = "checkpoint-server-ca"
	checkpointCADir        = "/etc/checkpoint-ca"
	checkpointCAKey        = "ca.crt"
	checkpointCAPath       = checkpointCADir + "/" + checkpointCAKey
)

var cnpgClusterGVK = schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Cluster"}

func (r *AgentRuntimeReconciler) checkpointCA(ctx context.Context, ai *aiv1.AIService, checkpoint *corev1.Secret) (string, error) {
	name, explicit := checkpoint.Annotations[checkpointCAAnnotation]
	if !explicit {
		var err error
		name, err = r.cloudNativePGCA(ctx, ai, string(checkpoint.Data["PG_HOST"]))
		if err != nil || name == "" {
			return "", err
		}
	}
	if len(validation.IsDNS1123Subdomain(name)) != 0 {
		return "", schemaState("InvalidCheckpointCA", "checkpoint CA reference must name a Secret in the AIService namespace")
	}

	ca := &corev1.Secret{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: name}, ca); err != nil {
		if apierrors.IsNotFound(err) {
			return "", schemaState("Pending", "waiting for the checkpoint PostgreSQL CA Secret")
		}
		return "", safeRuntimeError(err, "cannot read the checkpoint PostgreSQL CA Secret")
	}
	if !x509.NewCertPool().AppendCertsFromPEM(ca.Data[checkpointCAKey]) {
		return "", schemaState("InvalidCheckpointCA", "checkpoint PostgreSQL CA Secret must contain PEM certificates under ca.crt")
	}
	return name, nil
}

func (r *AgentRuntimeReconciler) cloudNativePGCA(ctx context.Context, ai *aiv1.AIService, host string) (string, error) {
	serviceName, ok := checkpointServiceName(host, ai.Namespace, ai.Spec.ClusterDomain)
	if !ok {
		return "", nil
	}
	service := &corev1.Service{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: serviceName}, service); err != nil {
		if apierrors.IsNotFound(err) {
			return "", nil
		}
		return "", safeRuntimeError(err, "cannot look up the checkpoint PostgreSQL Service")
	}
	owner := metav1.GetControllerOf(service)
	if service.Spec.Type == corev1.ServiceTypeExternalName || owner == nil ||
		owner.APIVersion != cnpgClusterGVK.GroupVersion().String() || owner.Kind != cnpgClusterGVK.Kind {
		return "", nil
	}

	// Unstructured reads go directly to the API. This avoids requiring a
	// CloudNativePG informer and list/watch permissions on other installations.
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: owner.Name}, cluster); err != nil {
		if apierrors.IsNotFound(err) {
			return "", schemaState("Pending", "waiting for the checkpoint CloudNativePG Cluster")
		}
		return "", safeRuntimeError(err, "cannot read the checkpoint CloudNativePG Cluster; check operator permissions and API availability")
	}
	if owner.UID == "" || owner.UID != cluster.GetUID() {
		return "", schemaState("Pending", "waiting for the checkpoint Service to be owned by the current CloudNativePG Cluster")
	}
	name, _, err := unstructured.NestedString(cluster.Object, "status", "certificates", "serverCASecret")
	if err != nil {
		return "", schemaState("InvalidCheckpointCA", "CloudNativePG returned an invalid server CA Secret reference")
	}
	if name == "" {
		return "", schemaState("Pending", "waiting for CloudNativePG to publish its server CA Secret reference")
	}
	return name, nil
}

func checkpointServiceName(host, namespace, domain string) (string, bool) {
	if domain == "" {
		domain = "cluster.local"
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	name, suffix, _ := strings.Cut(host, ".")
	if len(validation.IsDNS1035Label(name)) != 0 {
		return "", false
	}
	return name, suffix == "" || suffix == namespace || suffix == namespace+".svc" || suffix == namespace+".svc."+domain
}

func mountCheckpointCA(pod *corev1.PodSpec, name, modeEnv, pathEnv string) {
	if name == "" {
		return
	}
	pod.Volumes = append(pod.Volumes, corev1.Volume{
		Name: checkpointCAVolume,
		VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
			SecretName: name,
			Items:      []corev1.KeyToPath{{Key: checkpointCAKey, Path: checkpointCAKey}},
		}},
	})
	container := &pod.Containers[0]
	container.VolumeMounts = append(container.VolumeMounts, corev1.VolumeMount{
		Name: checkpointCAVolume, MountPath: checkpointCADir, ReadOnly: true,
	})
	container.Env = slices.DeleteFunc(container.Env, func(env corev1.EnvVar) bool {
		return env.Name == modeEnv || env.Name == pathEnv
	})
	container.Env = append(container.Env,
		corev1.EnvVar{Name: modeEnv, Value: "verify-full"},
		corev1.EnvVar{Name: pathEnv, Value: checkpointCAPath},
	)
}
