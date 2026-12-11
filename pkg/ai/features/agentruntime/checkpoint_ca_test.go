package agentruntime

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestCheckpointCAMountedInSchemaJobAndRuntime(t *testing.T) {
	for _, tc := range []struct {
		name, host, caSecret string
		discoverCNPG         bool
	}{
		{"CloudNativePG status selects the CA", "database-rw.default.svc.cluster.local", "cnpg-server-ca", true},
		{"existing external PostgreSQL", "postgres.customer.example", "customer-ca", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			r, ai, oldJob := schemaTestReconciler(t)
			oldJob.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
			require.NoError(t, r.Status().Update(ctx, oldJob))

			ca := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: tc.caSecret, Namespace: ai.Namespace},
				Data:       map[string][]byte{checkpointCAKey: testCheckpointCAPEM(t), "ca.key": []byte("not mounted")},
			}
			require.NoError(t, r.Create(ctx, ca))
			checkpoint := &corev1.Secret{}
			require.NoError(t, r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: ai.Spec.CheckpointDbSecretRef}, checkpoint))
			checkpoint.Data["PG_HOST"] = []byte(tc.host)
			checkpoint.Data["DATABASE_URL"] = []byte("postgresql://user:checkpoint-password-canary@" + tc.host + "/checkpoint?sslmode=require")
			checkpoint.Data["PGSSLMODE"] = []byte("require")
			if tc.discoverCNPG {
				cluster := &unstructured.Unstructured{Object: map[string]any{
					"apiVersion": cnpgClusterGVK.GroupVersion().String(), "kind": cnpgClusterGVK.Kind,
					"metadata": map[string]any{"name": "database", "namespace": ai.Namespace, "uid": "cnpg-uid"},
					"status":   map[string]any{"certificates": map[string]any{"serverCASecret": ca.Name}},
				}}
				require.NoError(t, r.Create(ctx, cluster))
				service := &corev1.Service{
					ObjectMeta: metav1.ObjectMeta{Name: "database-rw", Namespace: ai.Namespace, OwnerReferences: []metav1.OwnerReference{
						*metav1.NewControllerRef(cluster, cnpgClusterGVK),
					}},
				}
				require.NoError(t, r.Create(ctx, service))
			} else {
				checkpoint.Annotations = map[string]string{checkpointCAAnnotation: ca.Name}
			}
			require.NoError(t, r.Update(ctx, checkpoint))

			require.True(t, IsReconcileRetry(r.Reconcile(ctx, ai)))
			job := &batchv1.Job{}
			require.NoError(t, r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: agentRuntimeSchemaStatus(t, ai).JobName}, job))
			require.NotEqual(t, oldJob.Name, job.Name)
			assertCheckpointCAMount(t, job.Spec.Template.Spec, ca.Name, ai.Spec.CheckpointDbSecretRef, "PGSSLMODE", "PGSSLROOTCERT")
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
			require.NoError(t, r.Status().Update(ctx, job))

			require.NoError(t, r.Reconcile(ctx, ai))
			deployment := &appsv1.Deployment{}
			require.NoError(t, r.Get(ctx, client.ObjectKey{Namespace: ai.Namespace, Name: DeploymentName(ai.Name)}, deployment))
			assertCheckpointCAMount(t, deployment.Spec.Template.Spec, ca.Name, ai.Spec.CheckpointDbSecretRef, "PG_SSLMODE", "PG_SSL_CERT_PATH")
		})
	}
}

func TestCheckpointCARejectsInvalidExplicitReference(t *testing.T) {
	ctx := context.Background()
	r, ai, _ := schemaTestReconciler(t)
	checkpoint := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{checkpointCAAnnotation: "other-namespace/private-ca"}},
	}
	_, err := r.checkpointCA(ctx, ai, checkpoint)
	require.EqualError(t, err, "checkpoint CA reference must name a Secret in the AIService namespace")
	checkpoint.Annotations[checkpointCAAnnotation] = "missing-ca"
	_, err = r.checkpointCA(ctx, ai, checkpoint)
	require.True(t, IsReconcileRetry(err))
}

func assertCheckpointCAMount(t *testing.T, pod corev1.PodSpec, caName, checkpointName, modeEnv, pathEnv string) {
	t.Helper()
	var caVolume *corev1.SecretVolumeSource
	for _, volume := range pod.Volumes {
		if volume.Name == checkpointCAVolume {
			caVolume = volume.Secret
		}
	}
	require.NotNil(t, caVolume)
	require.Equal(t, caName, caVolume.SecretName)
	require.Equal(t, []corev1.KeyToPath{{Key: "ca.crt", Path: "ca.crt"}}, caVolume.Items)
	container := pod.Containers[0]
	require.Contains(t, container.VolumeMounts, corev1.VolumeMount{Name: checkpointCAVolume, MountPath: checkpointCADir, ReadOnly: true})
	require.Contains(t, container.Env, corev1.EnvVar{Name: modeEnv, Value: "verify-full"})
	require.Contains(t, container.Env, corev1.EnvVar{Name: pathEnv, Value: checkpointCAPath})
	require.Equal(t, checkpointName, container.EnvFrom[0].SecretRef.Name)
}

func testCheckpointCAPEM(t *testing.T) []byte {
	t.Helper()
	publicKey, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	now := time.Now()
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, publicKey, key)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
