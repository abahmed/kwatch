package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

func queueAttr(d Description) []QueueName {
	return ParseQueueNames(d.Attributes[AttrQueueNames].AsText())
}

func TestWorkloadTemplateNamesItsQueues(t *testing.T) {
	d := &appsv1.Deployment{}
	d.Name, d.Namespace = "worker", "shop"
	d.Spec.Template.Spec.Containers = []corev1.Container{{
		Env: []corev1.EnvVar{
			{Name: "KAFKA_GROUP_ID", Value: "orders"},
			{Name: "KAFKA_TOPICS", Value: "a.v1,b.v1"},
			{Name: "QUEUE_URL", Value: "amqp://u:p@mq"},
			{Name: "QUEUE_CONNECTION", Value: "redis"},
			{Name: "QUEUE_PASSWORD", Value: "hunter2"},
			{Name: "UNIX_GROUP_ID", Value: "1000"},
		},
		Args: []string{"--queue", "jobs", "--topic=c"},
	}}

	got, ok := DeploymentSchema().Describe(d)

	assert.True(t, ok)
	assert.Equal(t, []QueueName{{"group", "orders"}, {"topic", "a.v1"},
		{"topic", "b.v1"}, {"queue", "jobs"}, {"topic", "c"}},
		queueAttr(got))
}

func TestTemplateWithoutQueuesSaysNothing(t *testing.T) {
	d := &appsv1.Deployment{}
	d.Spec.Template.Spec.Containers = []corev1.Container{{
		Env: []corev1.EnvVar{{Name: "LOG_LEVEL", Value: "info"}}}}

	got, _ := DeploymentSchema().Describe(d)

	assert.NotContains(t, got.Attributes, AttrQueueNames)
}

func scaledObject() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "keda.sh/v1alpha1", "kind": "ScaledObject",
		"metadata": map[string]any{"name": "w", "namespace": "shop"},
		"spec": map[string]any{
			"scaleTargetRef": map[string]any{"name": "worker"},
			"triggers": []any{
				map[string]any{"type": "kafka", "metadata": map[string]any{
					"consumerGroup": "orders", "topic": "t1",
					"bootstrapServers": "kafka:9092"}},
				map[string]any{"type": "cron", "metadata": map[string]any{
					"start": "0 * * * *"}},
			},
		},
	}}
}

func TestScaledObjectNamesItsTargetAndQueues(t *testing.T) {
	kept, err := statusTransform(scaledObject())
	assert.NoError(t, err)

	got, ok := NewUnstructuredSchema("keda.sh", "ScaledObject").Describe(kept)

	assert.True(t, ok)
	assert.Equal(t, inventory.Text("deployment/worker"),
		got.Attributes[AttrScaleTarget])
	assert.Equal(t, []QueueName{{"group", "orders"}, {"topic", "t1"}},
		queueAttr(got))
	spec, _ := kept.(*unstructured.Unstructured).Object["spec"].(map[string]any)
	first := spec["triggers"].([]any)[0].(map[string]any)
	assert.NotContains(t, first["metadata"], "bootstrapServers")
	assert.Len(t, spec["triggers"], 1)
}

func TestErrorTextNamesQueues(t *testing.T) {
	assert.Equal(t, []QueueName{{"queue", "jobs"}},
		QueueNamesIn("NOT_FOUND - no queue 'jobs' in vhost"))
	assert.Equal(t, []QueueName{{"group", "billing-v2"}},
		QueueNamesIn("rebalance failed for consumer group billing-v2"))
	assert.Empty(t, QueueNamesIn("queue is full, topic not found"))
}
