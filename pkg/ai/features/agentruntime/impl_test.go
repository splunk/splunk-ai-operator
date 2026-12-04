package agentruntime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	certmanagerv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	cmmeta "github.com/cert-manager/cert-manager/pkg/apis/meta/v1"
	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	"github.com/splunk/splunk-ai-operator/pkg/ai/features/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/tools/record"
	ctrlclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const testSchemaImage = "docker.io/splunk/agent-runtime-schema-setup@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func buildAgentRuntimeTestScheme(t *testing.T) *runtime.Scheme {
	s := runtime.NewScheme()
	require.NoError(t, aiv1.AddToScheme(s))
	require.NoError(t, corev1.AddToScheme(s))
	require.NoError(t, discoveryv1.AddToScheme(s))
	require.NoError(t, networkingv1.AddToScheme(s))
	require.NoError(t, policyv1.AddToScheme(s))
	require.NoError(t, appsv1.AddToScheme(s))
	require.NoError(t, autoscalingv2.AddToScheme(s))
	require.NoError(t, batchv1.AddToScheme(s))
	require.NoError(t, monitoringv1.AddToScheme(s))
	require.NoError(t, certmanagerv1.AddToScheme(s))
	return s
}

func TestAgentRuntimeFactoryHandler_ReconcilesLifecycle(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/agent-runtime:test")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "docker.io/splunk/agent-runtime-provider-mltk:test")
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "agentcore_operations.loader:MLTKAgentLoader")
	t.Setenv(schemaSetupImageEnv, testSchemaImage)

	scheme := buildAgentRuntimeTestScheme(t)
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "lifecycle-agentruntime-mltk",
			Namespace: "default",
			UID:       types.UID("lifecycle-ai-service-uid"),
		},
		Spec: aiv1.AIServiceSpec{
			Feature: aiv1.FeatureSpec{
				Name:          "agentruntime",
				Provider:      "mltk",
				NetworkPolicy: testNetworkPolicy(),
				Env:           map[string]string{"PG_SSLMODE": "require"},
			},
			AIPlatformUrl:         "http://ray-head.default.svc.cluster.local:8000",
			CheckpointDbSecretRef: "mltk-postgres",
			Replicas:              1,
		},
	}

	checkpointSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "mltk-postgres", Namespace: "default", ResourceVersion: "1"},
		Type:       corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			"DATABASE_URL": []byte("postgresql://user:password@postgres.default.svc.cluster.local:5432/checkpoints"),
			"PG_HOST":      []byte("postgres.default.svc.cluster.local"),
			"PG_PORT":      []byte("5432"),
			"PG_USER":      []byte("user"),
			"PG_PASSWORD":  []byte("password"),
			"PG_DBNAME":    []byte("checkpoints"),
			"PGSSLMODE":    []byte("verify-full"),
		},
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&aiv1.AIService{}).WithObjects(ai, checkpointSecret).Build()
	factory := &AgentRuntimeFactory{}
	handler, err := factory.New(context.Background(), fakeClient, scheme, ai, record.NewFakeRecorder(20))
	require.NoError(t, err)

	require.ErrorContains(t, handler.Reconcile(context.Background(), ai), "waiting for schema Job completion")
	job := &batchv1.Job{}
	require.NoError(t, fakeClient.Get(context.Background(), types.NamespacedName{
		Name: agentRuntimeSchemaStatus(t, ai).JobName, Namespace: ai.Namespace,
	}, job))
	assert.Equal(t, []string{"sh", "-c"}, job.Spec.Template.Spec.Containers[0].Command)
	assert.Contains(t, job.Spec.Template.Spec.Containers[0].Args[0], "DATABASE_URL")
	assertEnv(t, job.Spec.Template.Spec.Containers[0].Env, "PG_SSLMODE", "require")
	for _, env := range job.Spec.Template.Spec.Containers[0].Env {
		assert.NotEqual(t, "PGSSLMODE", env.Name, "feature env must not override the Secret's PGSSLMODE")
	}
	assert.Error(t, fakeClient.Get(context.Background(), types.NamespacedName{
		Name: ai.Name + "-agentruntime-deployment", Namespace: ai.Namespace,
	}, &appsv1.Deployment{}))
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	require.NoError(t, fakeClient.Status().Update(context.Background(), job))
	require.NoError(t, handler.Reconcile(context.Background(), ai))

	for _, object := range []ctrlclient.Object{
		&corev1.ServiceAccount{},
		&corev1.ConfigMap{},
		&appsv1.Deployment{},
		&corev1.Service{},
		&autoscalingv2.HorizontalPodAutoscaler{},
	} {
		key := types.NamespacedName{Namespace: "default"}
		switch object.(type) {
		case *corev1.ServiceAccount:
			key.Name = ai.Name + "-sa"
		case *corev1.ConfigMap:
			key.Name = ai.Name + "-agentruntime-config"
		case *appsv1.Deployment:
			key.Name = ai.Name + "-agentruntime-deployment"
		case *corev1.Service:
			key.Name = agentRuntimeServiceName(ai.Name)
		case *autoscalingv2.HorizontalPodAutoscaler:
			key.Name = ai.Name + "-agentruntime-hpa"
		}
		require.NoError(t, fakeClient.Get(context.Background(), key, object))
	}

	assert.Equal(t, ai.Generation, ai.Status.ObservedGeneration)
	assertConditionTrue(t, ai.Status.Conditions, "ValidateReady")
	assertConditionTrue(t, ai.Status.Conditions, "ServiceAccountReady")
	assertConditionTrue(t, ai.Status.Conditions, "AgentRuntimeConfigMapReady")
	assertConditionTrue(t, ai.Status.Conditions, "PostgresSchemaSetupReady")
	assertConditionFalse(t, ai.Status.Conditions, "AgentRuntimeDeploymentReady")
	assertConditionTrue(t, ai.Status.Conditions, "AgentRuntimeHPAReady")
	assertConditionFalse(t, ai.Status.Conditions, "Ready")

	configMap := &corev1.ConfigMap{}
	require.NoError(t, fakeClient.Get(context.Background(), types.NamespacedName{
		Name:      ai.Name + "-agentruntime-config",
		Namespace: ai.Namespace,
	}, configMap))
	assert.Equal(t, "agentcore_operations.loader:MLTKAgentLoader", configMap.Data["agentModule"])
}

func assertConditionTrue(t *testing.T, conditions []metav1.Condition, conditionType string) {
	t.Helper()
	for _, condition := range conditions {
		if condition.Type == conditionType {
			assert.Equal(t, metav1.ConditionTrue, condition.Status, conditionType)
			return
		}
	}
	t.Fatalf("missing condition %s", conditionType)
}

func TestAgentRuntimeReconciler_BuildsDeploymentServiceAndHPA(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/agent-runtime:test")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "docker.io/splunk/agent-runtime-provider-mltk:test")
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "agentcore_operations.loader:MLTKAgentLoader")
	defer os.Unsetenv("RELATED_IMAGE_AGENT_RUNTIME_BASE")
	defer os.Unsetenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK")
	defer os.Unsetenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK")

	scheme := buildAgentRuntimeTestScheme(t)
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "stack-agentruntime-mltk",
			Namespace: "default",
			UID:       types.UID("ai-service-uid"),
		},
		Spec: aiv1.AIServiceSpec{
			Feature: aiv1.FeatureSpec{
				Name:          "agentruntime",
				Provider:      "mltk",
				NetworkPolicy: testNetworkPolicy(),
				Env: map[string]string{
					"PG_DBNAME": "checkpoints",
					"PG_HOST":   "postgres.default.svc.cluster.local",
				},
			},
			AIPlatformUrl:         "http://ray-head.default.svc.cluster.local:8000",
			VectorDbUrl:           "weaviate.default.svc.cluster.local",
			ServiceAccountName:    "agentruntime-sa",
			CheckpointDbSecretRef: "mltk-postgres",
			MinReplicas:           int32PtrForAgentRuntimeTest(1),
			MaxReplicas:           int32PtrForAgentRuntimeTest(4),
			TargetCPUUtilization:  int32PtrForAgentRuntimeTest(60),
			Replicas:              1,
			NodeSelector:          map[string]string{"splunk.ai/workload-type": "cpu"},
			Metrics:               aiv1.MetricsConfig{Enabled: true, Path: "/metrics"},
			ServiceTemplate:       corev1.Service{Spec: corev1.ServiceSpec{Type: corev1.ServiceTypeNodePort}},
		},
	}
	defaultAgentRuntimeSpec(ai)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&aiv1.AIService{}).WithObjects(ai).Build()
	reconciler := &AgentRuntimeReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: record.NewFakeRecorder(10),
	}

	_, err := reconciler.reconcileDeployment(context.Background(), ai)
	require.NoError(t, err)
	require.NoError(t, reconciler.reconcileService(context.Background(), ai))
	require.NoError(t, reconciler.reconcileHPA(context.Background(), ai))

	deployment := &appsv1.Deployment{}
	require.NoError(t, fakeClient.Get(context.Background(),
		types.NamespacedName{Name: "stack-agentruntime-mltk-agentruntime-deployment", Namespace: "default"}, deployment))
	require.Equal(t, ptr(int32(1)), deployment.Spec.Replicas)
	require.Len(t, deployment.Spec.Template.Spec.InitContainers, 1)
	assert.Equal(t, "fetch-provider-wheel", deployment.Spec.Template.Spec.InitContainers[0].Name)
	assert.Equal(t, "docker.io/splunk/agent-runtime-provider-mltk:test", deployment.Spec.Template.Spec.InitContainers[0].Image)
	require.Len(t, deployment.Spec.Template.Spec.Containers, 1)
	container := deployment.Spec.Template.Spec.Containers[0]
	assert.Equal(t, "docker.io/splunk/agent-runtime:test", container.Image)
	assert.Equal(t, map[string]string{"splunk.ai/workload-type": "cpu"}, deployment.Spec.Template.Spec.NodeSelector)
	assertEnv(t, container.Env, "AGENT_LOADERS", `{"agent-builder":"agentcore_operations.loader:MLTKAgentLoader","mltk":"agentcore_operations.loader:MLTKAgentLoader"}`)
	for _, entry := range container.Env {
		assert.NotEqual(t, "AGENT_MODULE", entry.Name)
	}
	assertEnv(t, container.Env, "PYTHONPATH", sharedPackagesPath)
	assertEnv(t, container.Env, "PLATFORM_URL", "http://ray-head.default.svc.cluster.local:8000")
	assertEnv(t, container.Env, "VECTOR_DB_URL", "weaviate.default.svc.cluster.local")
	assertEnv(t, container.Env, "PG_DBNAME", "checkpoints")
	assertEnv(t, container.Env, "PG_HOST", "postgres.default.svc.cluster.local")
	require.Len(t, deployment.Spec.Template.Spec.Volumes, 1)
	assert.Equal(t, "provider-packages", deployment.Spec.Template.Spec.Volumes[0].Name)
	assert.NotNil(t, deployment.Spec.Template.Spec.Volumes[0].EmptyDir)

	svc := &corev1.Service{}
	require.NoError(t, fakeClient.Get(context.Background(),
		types.NamespacedName{Name: "stack-agentruntime-mltk-svc", Namespace: "default"}, svc))
	assert.Equal(t, corev1.ServiceTypeClusterIP, svc.Spec.Type)
	assert.Equal(t, map[string]string{"app": ai.Name, "component": ai.Name}, svc.Spec.Selector)
	assert.True(t, metav1.IsControlledBy(svc, ai))

	hpa := &autoscalingv2.HorizontalPodAutoscaler{}
	require.NoError(t, fakeClient.Get(context.Background(),
		types.NamespacedName{Name: "stack-agentruntime-mltk-agentruntime-hpa", Namespace: "default"}, hpa))
	require.NotNil(t, hpa.Spec.MinReplicas)
	assert.Equal(t, int32(1), *hpa.Spec.MinReplicas)
	assert.Equal(t, int32(4), hpa.Spec.MaxReplicas)
	assert.Equal(t, "stack-agentruntime-mltk-agentruntime-deployment", hpa.Spec.ScaleTargetRef.Name)
	require.Len(t, hpa.Spec.Metrics, 1)
	require.NotNil(t, hpa.Spec.Metrics[0].Resource)
	require.NotNil(t, hpa.Spec.Metrics[0].Resource.Target.AverageUtilization)
	assert.Equal(t, int32(60), *hpa.Spec.Metrics[0].Resource.Target.AverageUtilization)
}

func TestAgentRuntimeReconciler_ReconcilesOnlyOwnedService(t *testing.T) {
	ctx := context.Background()
	scheme := buildAgentRuntimeTestScheme(t)
	ai := &aiv1.AIService{ObjectMeta: metav1.ObjectMeta{Name: "runtime", Namespace: "default", UID: "current-uid"}}

	for _, tc := range []struct {
		name      string
		ownerName string
		ownerUID  types.UID
	}{
		{name: "unowned"},
		{name: "other controller", ownerName: "other-runtime", ownerUID: "other-uid"},
		{name: "previous controller UID", ownerName: ai.Name, ownerUID: "previous-uid"},
		{name: "current controller", ownerName: ai.Name, ownerUID: ai.UID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &corev1.Service{
				ObjectMeta: metav1.ObjectMeta{Name: agentRuntimeServiceName(ai.Name), Namespace: ai.Namespace},
				Spec: corev1.ServiceSpec{
					Type:                     corev1.ServiceTypeNodePort,
					Selector:                 map[string]string{"app": "old-workload"},
					Ports:                    []corev1.ServicePort{{Name: "old-port", Port: 81, NodePort: 30081}},
					ExternalIPs:              []string{"192.0.2.1"},
					PublishNotReadyAddresses: true,
				},
			}
			if tc.ownerUID != "" {
				owner := ai.DeepCopy()
				owner.Name, owner.UID = tc.ownerName, tc.ownerUID
				require.NoError(t, controllerutil.SetControllerReference(owner, svc, scheme))
			}
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(svc).Build()
			r := &AgentRuntimeReconciler{Client: c, Scheme: scheme, Recorder: record.NewFakeRecorder(10)}
			key := ctrlclient.ObjectKeyFromObject(svc)
			require.NoError(t, c.Get(ctx, key, svc))
			before := svc.DeepCopy()

			err := r.reconcileService(ctx, ai)
			require.NoError(t, c.Get(ctx, key, svc))
			if tc.ownerUID != ai.UID {
				var conflict *common.OwnershipConflictError
				require.ErrorAs(t, err, &conflict)
				assert.Equal(t, &common.OwnershipConflictError{Kind: "Service", Namespace: key.Namespace, Name: key.Name}, conflict)
				assert.Equal(t, before, svc)
				return
			}
			require.NoError(t, err)
			assert.True(t, metav1.IsControlledBy(svc, ai))
			assert.Equal(t, corev1.ServiceTypeClusterIP, svc.Spec.Type)
			assert.Equal(t, agentRuntimeSelectorLabels(ai), svc.Spec.Selector)
			assert.Equal(t, runtimeServicePorts(), svc.Spec.Ports)
			assert.Empty(t, svc.Spec.ExternalIPs)
			assert.False(t, svc.Spec.PublishNotReadyAddresses)
		})
	}
}

func TestAgentRuntimeReconciler_ReconcilesServiceMonitorLikeSAIA(t *testing.T) {
	ctx := context.Background()
	scheme := buildAgentRuntimeTestScheme(t)
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "stack-agentruntime-mltk",
			Namespace: "default",
			UID:       types.UID("agent-runtime-monitor-uid"),
			Labels:    map[string]string{"app": "custom-app", "component": "custom-component"},
		},
		Spec: aiv1.AIServiceSpec{
			Feature: aiv1.FeatureSpec{Name: "agentruntime", Provider: "mltk", NetworkPolicy: testNetworkPolicy()},
			Metrics: aiv1.MetricsConfig{
				Enabled: true,
				Path:    "/custom-metrics",
				Port:    12345,
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&aiv1.AIService{}).WithObjects(ai).Build()
	reconciler := &AgentRuntimeReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: record.NewFakeRecorder(10),
	}

	require.NoError(t, reconciler.reconcileService(ctx, ai))
	require.NoError(t, reconciler.reconcileServiceMonitor(ctx, ai))

	monitor := &monitoringv1.ServiceMonitor{}
	require.NoError(t, fakeClient.Get(ctx, types.NamespacedName{
		Name:      ai.Name + "-agentruntime-metrics",
		Namespace: ai.Namespace,
	}, monitor))
	assert.Equal(t, agentRuntimeSelectorLabels(ai), monitor.Spec.Selector.MatchLabels)
	require.Len(t, monitor.Spec.Endpoints, 1)
	assert.Equal(t, "metrics", monitor.Spec.Endpoints[0].Port)
	assert.Equal(t, "/custom-metrics", monitor.Spec.Endpoints[0].Path)
	assert.Equal(t, "http", monitor.Spec.Endpoints[0].Scheme)
	assert.Equal(t, ai.UID, monitor.OwnerReferences[0].UID)

	service := &corev1.Service{}
	require.NoError(t, fakeClient.Get(ctx, ctrlclient.ObjectKey{Namespace: ai.Namespace, Name: ServiceName(ai.Name)}, service))
	selector, err := metav1.LabelSelectorAsSelector(&monitor.Spec.Selector)
	require.NoError(t, err)
	assert.True(t, selector.Matches(labels.Set(service.Labels)))
	assert.Contains(t, service.Spec.Ports, corev1.ServicePort{
		Name: "metrics", Port: 9090, TargetPort: intstr.FromInt(9090), Protocol: corev1.ProtocolTCP,
	})

	ai.Spec.Metrics.Path = ""
	require.NoError(t, reconciler.reconcileServiceMonitor(ctx, ai))
	require.NoError(t, fakeClient.Get(ctx, ctrlclient.ObjectKeyFromObject(monitor), monitor))
	assert.Equal(t, "/metrics", monitor.Spec.Endpoints[0].Path)
}

func TestAgentRuntimeReconciler_DefaultsOmittedHPAFields(t *testing.T) {
	scheme := buildAgentRuntimeTestScheme(t)
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "stack-agentruntime-mltk",
			Namespace: "default",
			UID:       types.UID("ai-service-uid"),
		},
		Spec: aiv1.AIServiceSpec{
			Feature: aiv1.FeatureSpec{
				Name:          "agentruntime",
				Provider:      "mltk",
				NetworkPolicy: testNetworkPolicy(),
			},
			Replicas: 1,
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&aiv1.AIService{}).WithObjects(ai).Build()
	reconciler := &AgentRuntimeReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: record.NewFakeRecorder(10),
	}

	require.NoError(t, reconciler.reconcileHPA(context.Background(), ai))

	hpa := &autoscalingv2.HorizontalPodAutoscaler{}
	require.NoError(t, fakeClient.Get(context.Background(),
		types.NamespacedName{Name: "stack-agentruntime-mltk-agentruntime-hpa", Namespace: "default"}, hpa))
	require.NotNil(t, hpa.Spec.MinReplicas)
	assert.Equal(t, int32(1), *hpa.Spec.MinReplicas)
	assert.Equal(t, int32(4), hpa.Spec.MaxReplicas)
	require.Len(t, hpa.Spec.Metrics, 1)
	require.NotNil(t, hpa.Spec.Metrics[0].Resource)
	require.NotNil(t, hpa.Spec.Metrics[0].Resource.Target.AverageUtilization)
	assert.Equal(t, int32(60), *hpa.Spec.Metrics[0].Resource.Target.AverageUtilization)
	assert.Nil(t, ai.Spec.MinReplicas)
	assert.Nil(t, ai.Spec.MaxReplicas)
	assert.Nil(t, ai.Spec.TargetCPUUtilization)
}

func TestAgentRuntimeServiceName_StaysWithinDNSLabelLimit(t *testing.T) {
	shortName := "stack-agentruntime-mltk"
	assert.Equal(t, shortName+"-svc", agentRuntimeServiceName(shortName))

	longName := "very-long-ai-platform-name-for-agent-runtime-provider-name-bounds-agentruntime-mltk"
	serviceName := agentRuntimeServiceName(longName)
	require.LessOrEqual(t, len(serviceName), 63)
	assert.True(t, strings.HasSuffix(serviceName, "-svc"))
	assert.NotEqual(t, longName+"-svc", serviceName)
}

func TestAgentRuntimeReconciler_BoundsSelectorsForLongAIServiceName(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/agent-runtime:test")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "docker.io/splunk/agent-runtime-provider-mltk:test")
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "agentcore_operations.loader:MLTKAgentLoader")

	scheme := buildAgentRuntimeTestScheme(t)
	longName := "very-long-ai-platform-name-for-agent-runtime-provider-name-bounds-agentruntime-mltk"
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{
			Name:      longName,
			Namespace: "default",
			UID:       types.UID("ai-service-uid"),
		},
		Spec: aiv1.AIServiceSpec{
			Feature: aiv1.FeatureSpec{
				Name:          "agentruntime",
				Provider:      "mltk",
				NetworkPolicy: testNetworkPolicy(),
			},
			AIPlatformUrl:         "http://ray-head.default.svc.cluster.local:8000",
			CheckpointDbSecretRef: "mltk-postgres",
			Replicas:              1,
		},
	}
	defaultAgentRuntimeSpec(ai)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&aiv1.AIService{}).WithObjects(ai).Build()
	reconciler := &AgentRuntimeReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: record.NewFakeRecorder(10),
	}

	_, err := reconciler.reconcileDeployment(context.Background(), ai)
	require.NoError(t, err)
	require.NoError(t, reconciler.reconcileService(context.Background(), ai))

	deployment := &appsv1.Deployment{}
	require.NoError(t, fakeClient.Get(context.Background(),
		types.NamespacedName{Name: longName + "-agentruntime-deployment", Namespace: "default"}, deployment))
	selectorLabels := deployment.Spec.Selector.MatchLabels
	require.LessOrEqual(t, len(selectorLabels["app"]), maxDNSLabelLength)
	require.LessOrEqual(t, len(selectorLabels["component"]), maxDNSLabelLength)
	assert.Equal(t, selectorLabels["app"], deployment.Labels["app"])
	assert.Equal(t, selectorLabels["component"], deployment.Labels["component"])
	assert.Equal(t, selectorLabels, deployment.Spec.Template.Labels)
	require.Len(t, deployment.Spec.Template.Spec.Containers, 1)
	assert.LessOrEqual(t, len(deployment.Spec.Template.Spec.Containers[0].Name), maxDNSLabelLength)

	svc := &corev1.Service{}
	require.NoError(t, fakeClient.Get(context.Background(),
		types.NamespacedName{Name: agentRuntimeServiceName(longName), Namespace: "default"}, svc))
	assert.Equal(t, selectorLabels, svc.Spec.Selector)
	assert.Equal(t, selectorLabels["app"], svc.Labels["app"])
	assert.Equal(t, selectorLabels["component"], svc.Labels["component"])
}

func TestResolveBaseImageRequiresRequestedRuntimeVersion(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/agent-runtime:latest")

	ai := &aiv1.AIService{Spec: aiv1.AIServiceSpec{RuntimeVersion: "v2.0.0"}}
	_, err := resolveBaseImage(ai)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "RELATED_IMAGE_AGENT_RUNTIME_BASE_V2_0_0")

	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE_V2_0_0", "docker.io/splunk/agent-runtime:v2.0.0")
	image, err := resolveBaseImage(ai)
	require.NoError(t, err)
	assert.Equal(t, "docker.io/splunk/agent-runtime:v2.0.0", image)
}

func TestResolveAgentRuntimeConfigResolvesBaseCarrierAndModule(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/agent-runtime:default")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE_V2_0_0", "docker.io/splunk/agent-runtime:v2.0.0")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "docker.io/splunk/agent-runtime-provider-mltk:test")
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "agentcore_operations.loader:MLTKAgentLoader")

	ai := &aiv1.AIService{Spec: aiv1.AIServiceSpec{
		Feature:        aiv1.FeatureSpec{Provider: "mltk"},
		RuntimeVersion: "v2.0.0",
	}}

	config, err := resolveAgentRuntimeConfig(ai)

	require.NoError(t, err)
	assert.Equal(t, "docker.io/splunk/agent-runtime:v2.0.0", config.BaseImage)
	assert.Equal(t, "docker.io/splunk/agent-runtime-provider-mltk:test", config.ProviderImage)
	assert.Equal(t, "agentcore_operations.loader:MLTKAgentLoader", config.AgentModule)
}

func TestResolveAgentRuntimeConfigRequiresProviderCarrierImage(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/agent-runtime:test")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "")
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "agentcore_operations.loader:MLTKAgentLoader")

	ai := &aiv1.AIService{Spec: aiv1.AIServiceSpec{
		Feature: aiv1.FeatureSpec{Provider: "mltk"},
	}}

	_, err := resolveAgentRuntimeConfig(ai)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK")
}

func TestResolveAgentModuleRequiresProviderMapping(t *testing.T) {
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "")

	_, err := resolveAgentModule("mltk")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK must be set")
}

func TestResolveAgentModuleRejectsUnknownProviderWithoutMapping(t *testing.T) {
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_UNKNOWN", "")

	_, err := resolveAgentModule("unknown")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "RELATED_AGENT_RUNTIME_MODULE_PROVIDER_UNKNOWN")
}

func TestResolveAgentModuleRejectsMalformedMapping(t *testing.T) {
	invalidModules := []string{
		"agentcore_operations.loader",
		"agentcore_operations.loader:",
		":MLTKAgentLoader",
		"agentcore_operations.loader:MLTK-AgentLoader",
		"agentcore_operations.loader:MLTKAgentLoader extra",
	}

	for _, module := range invalidModules {
		t.Run(module, func(t *testing.T) {
			t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", module)

			_, err := resolveAgentModule("mltk")

			require.Error(t, err)
			assert.Contains(t, err.Error(), "expected package.module:ClassName")
			assert.NotContains(t, err.Error(), module, "invalid input is not echoed in diagnostics")
		})
	}
}

func TestAgentRuntimeReconcileStopsBeforeResourcesWhenValidationFails(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/agent-runtime:test")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "")
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "agentcore_operations.loader:MLTKAgentLoader")
	t.Setenv(schemaSetupImageEnv, testSchemaImage)

	scheme := buildAgentRuntimeTestScheme(t)
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "invalid-agentruntime-mltk",
			Namespace: "default",
			UID:       types.UID("invalid-ai-service-uid"),
		},
		Spec: aiv1.AIServiceSpec{
			Feature:               aiv1.FeatureSpec{Name: "agentruntime", Provider: "mltk", NetworkPolicy: testNetworkPolicy()},
			AIPlatformUrl:         "http://ray-head.default.svc.cluster.local:8000",
			CheckpointDbSecretRef: "mltk-postgres",
			Replicas:              1,
		},
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&aiv1.AIService{}).WithObjects(ai).Build()
	reconciler := &AgentRuntimeReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: record.NewFakeRecorder(10),
	}

	err := reconciler.Reconcile(context.Background(), ai)

	require.Error(t, err)
	assertConditionFalse(t, ai.Status.Conditions, "ValidateReady")
	assert.Error(t, fakeClient.Get(context.Background(), types.NamespacedName{
		Name:      ai.Name + "-sa",
		Namespace: ai.Namespace,
	}, &corev1.ServiceAccount{}))
	assert.Error(t, fakeClient.Get(context.Background(), types.NamespacedName{
		Name:      ai.Name + "-agentruntime-config",
		Namespace: ai.Namespace,
	}, &corev1.ConfigMap{}))
}

func TestAgentRuntimeReconcileStopsBeforeResourcesWhenAgentModuleIsInvalid(t *testing.T) {
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_BASE", "docker.io/splunk/agent-runtime:test")
	t.Setenv("RELATED_IMAGE_AGENT_RUNTIME_PROVIDER_MLTK", "docker.io/splunk/agent-runtime-provider-mltk:test")
	t.Setenv("RELATED_AGENT_RUNTIME_MODULE_PROVIDER_MLTK", "agentcore_operations.loader:MLTK-AgentLoader")
	t.Setenv(schemaSetupImageEnv, testSchemaImage)

	scheme := buildAgentRuntimeTestScheme(t)
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "invalid-module-agentruntime-mltk",
			Namespace: "default",
			UID:       types.UID("invalid-module-ai-service-uid"),
		},
		Spec: aiv1.AIServiceSpec{
			Feature:               aiv1.FeatureSpec{Name: "agentruntime", Provider: "mltk", NetworkPolicy: testNetworkPolicy()},
			AIPlatformUrl:         "http://ray-head.default.svc.cluster.local:8000",
			CheckpointDbSecretRef: "mltk-postgres",
			Replicas:              1,
		},
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&aiv1.AIService{}).WithObjects(ai).Build()
	reconciler := &AgentRuntimeReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: record.NewFakeRecorder(10),
	}

	err := reconciler.Reconcile(context.Background(), ai)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected package.module:ClassName")
	assertConditionFalse(t, ai.Status.Conditions, "ValidateReady")
	assert.Error(t, fakeClient.Get(context.Background(), types.NamespacedName{
		Name:      ai.Name + "-sa",
		Namespace: ai.Namespace,
	}, &corev1.ServiceAccount{}))
	assert.Error(t, fakeClient.Get(context.Background(), types.NamespacedName{
		Name:      ai.Name + "-agentruntime-config",
		Namespace: ai.Namespace,
	}, &corev1.ConfigMap{}))
}

func assertConditionFalse(t *testing.T, conditions []metav1.Condition, conditionType string) {
	t.Helper()
	for _, condition := range conditions {
		if condition.Type == conditionType {
			assert.Equal(t, metav1.ConditionFalse, condition.Status, conditionType)
			return
		}
	}
	t.Fatalf("missing condition %s", conditionType)
}

func int32PtrForAgentRuntimeTest(value int32) *int32 {
	return &value
}

func assertEnv(t *testing.T, env []corev1.EnvVar, name, value string) {
	t.Helper()
	for _, item := range env {
		if item.Name == name {
			assert.Equal(t, value, item.Value)
			return
		}
	}
	t.Fatalf("missing env %s", name)
}

func TestValidateSchemaSetupCredentialsRejectsFeatureEnvFallback(t *testing.T) {
	secret := &corev1.Secret{Data: map[string][]byte{"DATABASE_URL": []byte("postgresql://legacy")}}
	featureEnv := map[string]string{
		"PG_HOST":     "postgres",
		"PG_USER":     "user",
		"PG_PASSWORD": "password",
		"PG_DBNAME":   "checkpoints",
	}

	require.Error(t, validateSchemaSetupCredentials(secret, featureEnv))
	require.Error(t, validateSchemaSetupCredentials(secret, nil))
	require.Error(t, validateSchemaSetupCredentials(&corev1.Secret{Type: corev1.SecretTypeOpaque, Data: map[string][]byte{
		"PG_HOST":     []byte("postgres"),
		"PG_USER":     []byte("user"),
		"PG_PASSWORD": []byte("password"),
		"PG_DBNAME":   []byte("checkpoints"),
	}}, nil))
}

func TestSchemaSetupCommandDoesNotExportEmptyPGSSLMODE(t *testing.T) {
	tests := []struct {
		name string
		env  []string
		want string
	}{
		{name: "no SSL setting", want: "unset"},
		{name: "empty standard setting", env: []string{"PGSSLMODE="}, want: "unset"},
		{name: "runtime setting", env: []string{"PG_SSLMODE=require"}, want: "set:require"},
		{name: "standard setting wins", env: []string{"PGSSLMODE=verify-full", "PG_SSLMODE=require"}, want: "set:verify-full"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			capture := filepath.Join(dir, "sslmode")
			pgIsReady := `#!/bin/sh
if [ "${PGSSLMODE+x}" = x ]; then
  printf 'set:%s\n' "$PGSSLMODE" > "$SSL_MODE_CAPTURE"
else
  printf 'unset\n' > "$SSL_MODE_CAPTURE"
fi
exit 0
`
			require.NoError(t, os.WriteFile(filepath.Join(dir, "pg_isready"), []byte(pgIsReady), 0755))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "psql"), []byte("#!/bin/sh\nexit 0\n"), 0755))

			cmd := exec.Command("sh", "-c", schemaSetupCommand)
			cmd.Env = append([]string{
				"PATH=" + dir + ":" + os.Getenv("PATH"),
				"DATABASE_URL=postgresql://user:password@localhost/checkpoints",
				"SSL_MODE_CAPTURE=" + capture,
			}, tt.env...)
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, string(output))
			observed, err := os.ReadFile(capture)
			require.NoError(t, err)
			assert.Equal(t, tt.want, strings.TrimSpace(string(observed)))
		})
	}
}

func TestAgentRuntimeReconcileCertificate_UsesCommonReconciler(t *testing.T) {
	scheme := buildAgentRuntimeTestScheme(t)
	ai := &aiv1.AIService{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "stack-agentruntime-mltk",
			Namespace: "default",
			UID:       types.UID("agent-runtime-ai-service-uid"),
		},
		Spec: aiv1.AIServiceSpec{
			Feature:       aiv1.FeatureSpec{Name: "agentruntime", Provider: "mltk", NetworkPolicy: testNetworkPolicy()},
			MTLS:          aiv1.MTLSConfig{Enabled: true, Termination: "operator", IssuerRef: cmmeta.ObjectReference{Name: "issuer", Kind: "ClusterIssuer"}},
			Replicas:      1,
			AIPlatformUrl: "http://platform:8000",
		},
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&aiv1.AIService{}).WithObjects(ai).Build()
	reconciler := &AgentRuntimeReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: record.NewFakeRecorder(10),
	}

	require.NoError(t, reconciler.reconcileCertificate(context.Background(), ai))
	require.NoError(t, reconciler.reconcileCertificate(context.Background(), ai))

	cert := &certmanagerv1.Certificate{}
	require.NoError(t, fakeClient.Get(context.Background(), types.NamespacedName{
		Name: "stack-agentruntime-mltk-agentruntime-cert", Namespace: "default",
	}, cert))
	assert.Equal(t, "stack-agentruntime-mltk-tls", cert.Spec.SecretName)
	assert.Equal(t, "issuer", cert.Spec.IssuerRef.Name)
	assert.Equal(t, "ClusterIssuer", cert.Spec.IssuerRef.Kind)
	assert.Equal(t, []string{
		agentRuntimeWorkloadName(ai.Name),
		agentRuntimeServiceName(ai.Name),
		agentRuntimeServiceName(ai.Name) + ".default.svc",
	}, cert.Spec.DNSNames)
	assert.Equal(t, ai.UID, cert.OwnerReferences[0].UID)
}
