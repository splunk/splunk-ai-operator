package agentruntime

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	aiv1 "github.com/splunk/splunk-ai-operator/api/v1"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type lifecycleCollector struct {
	reader                                      client.Reader
	schema, ready, endpoint, desired, available *prometheus.Desc
}

// NewLifecycleCollector reads persisted status from the operator's cache. Scrape-time
// collection also drops samples for deleted services and old profiles automatically.
func NewLifecycleCollector(reader client.Reader) prometheus.Collector {
	// Prometheus discovery already uses "namespace" and "service" for the scrape target.
	labels := []string{"ai_namespace", "ai_service", "profile"}
	return &lifecycleCollector{
		reader: reader,
		schema: prometheus.NewDesc("splunk_ai_agentruntime_schema_status",
			"Current schema migration status. Only the current status is exposed with value 1.",
			[]string{"ai_namespace", "ai_service", "profile", "status"}, nil),
		ready: prometheus.NewDesc("splunk_ai_agentruntime_ready",
			"Runtime readiness from the current AIService condition.", labels, nil),
		endpoint: prometheus.NewDesc("splunk_ai_agentruntime_endpoint_ready",
			"Whether the runtime Service has a usable application endpoint.", labels, nil),
		desired: prometheus.NewDesc("splunk_ai_agentruntime_desired_replicas",
			"Desired replicas of the observed runtime Deployment.", labels, nil),
		available: prometheus.NewDesc("splunk_ai_agentruntime_available_replicas",
			"Available replicas of the observed runtime Deployment.", labels, nil),
	}
}

func (c *lifecycleCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, desc := range []*prometheus.Desc{c.schema, c.ready, c.endpoint, c.desired, c.available} {
		ch <- desc
	}
}

func (c *lifecycleCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var services aiv1.AIServiceList
	if err := c.reader.List(ctx, &services); err != nil {
		return
	}
	for i := range services.Items {
		ai := &services.Items[i]
		if ai.Spec.Feature.Name == "agentruntime" && ai.DeletionTimestamp.IsZero() {
			c.collectService(ctx, ch, ai)
		}
	}
}

func (c *lifecycleCollector) collectService(ctx context.Context, ch chan<- prometheus.Metric, ai *aiv1.AIService) {
	profile := c.profile(ctx, ai)
	send := func(desc *prometheus.Desc, value float64) {
		ch <- prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, value, ai.Namespace, ai.Name, profile)
	}
	ch <- prometheus.MustNewConstMetric(c.schema, prometheus.GaugeValue, 1,
		ai.Namespace, ai.Name, profile, migrationStatus(currentMonitoringCondition(ai, schemaReady)))

	for _, signal := range []struct {
		condition string
		desc      *prometheus.Desc
	}{{"Ready", c.ready}, {endpointReady, c.endpoint}} {
		condition := currentMonitoringCondition(ai, signal.condition)
		if condition == nil || condition.Reason == "ObservationFailed" {
			continue
		}
		switch condition.Status {
		case metav1.ConditionTrue:
			send(signal.desc, 1)
		case metav1.ConditionFalse:
			send(signal.desc, 0)
		}
	}

	// Use the Deployment scale target because the HPA changes it independently
	// of the AIService. Omit both counts while the new target is unobserved.
	var deployment appsv1.Deployment
	key := client.ObjectKey{Namespace: ai.Namespace, Name: agentRuntimeDeploymentName(ai.Name)}
	if err := c.reader.Get(ctx, key, &deployment); err != nil || !metav1.IsControlledBy(&deployment, ai) ||
		!deployment.DeletionTimestamp.IsZero() || deployment.Spec.Replicas == nil ||
		deployment.Status.ObservedGeneration < deployment.Generation {
		return
	}
	send(c.desired, float64(*deployment.Spec.Replicas))
	send(c.available, float64(deployment.Status.AvailableReplicas))
}

func (c *lifecycleCollector) profile(ctx context.Context, ai *aiv1.AIService) string {
	owner := metav1.GetControllerOf(ai)
	if owner == nil || owner.APIVersion != aiv1.GroupVersion.String() || owner.Kind != "AIPlatform" {
		return "standalone"
	}
	var platform aiv1.AIPlatform
	key := client.ObjectKey{Namespace: ai.Namespace, Name: owner.Name}
	if err := c.reader.Get(ctx, key, &platform); err != nil || platform.UID != owner.UID ||
		!platform.DeletionTimestamp.IsZero() || !platform.Spec.Profile.IsValid() {
		return "unknown"
	}
	return string(platform.Spec.ResolvedProfile())
}

func currentMonitoringCondition(ai *aiv1.AIService, kind string) *metav1.Condition {
	condition := meta.FindStatusCondition(ai.Status.Conditions, kind)
	if condition == nil || condition.ObservedGeneration != ai.Generation {
		return nil
	}
	return condition
}

func migrationStatus(condition *metav1.Condition) string {
	if condition == nil {
		return "unknown"
	}
	switch condition.Status {
	case metav1.ConditionTrue:
		return "succeeded"
	case metav1.ConditionFalse:
		// Publish controlled values. Conditions can carry arbitrary diagnostic text.
		switch condition.Reason {
		case "Failed":
			return "failed"
		case "TimedOut":
			return "timed_out"
		case "Pending", "Superseded":
			return "pending"
		default:
			return "not_ready"
		}
	case metav1.ConditionUnknown:
		if condition.Reason == "Blocked" {
			return "blocked"
		}
	}
	return "unknown"
}
