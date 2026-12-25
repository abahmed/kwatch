package investigate

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

var shopWorker = inventory.CoreID(kube.KindDeployment, "shop", "worker")

// queueBackend answers by the metric a query names.
type queueBackend map[string][]observe.Series

func (b queueBackend) run(
	_ context.Context, query string, _, _ time.Time, _ time.Duration,
) ([]observe.Series, error) {
	for metric, series := range b {
		if strings.Contains(query, metric) {
			return series, nil
		}
	}
	return nil, nil
}

// hourOf is a series from value first an hour ago to last now.
func hourOf(labels map[string]string, first, last float64) observe.Series {
	return observe.Series{Labels: labels, Points: []observe.Point{
		{At: investigatedAt.Add(-time.Hour), Value: first},
		{At: investigatedAt, Value: last}}}
}

// queueModel holds a worker pod of Deployment "worker" whose template
// writes names, and the other observations.
func queueModel(
	t *testing.T, names string, more ...inventory.Observation,
) *inventory.Model {
	t.Helper()
	attrs := map[string]inventory.Value{}
	if names != "" {
		attrs[kube.AttrQueueNames] = inventory.Text(names)
	}
	pod := inventory.CoreID(kube.KindPod, "shop", "worker-1")
	return testModel(t, append([]inventory.Observation{
		observed(shopWorker, attrs), observed(pod, nil),
		related(pod, inventory.OwnedBy, shopWorker),
		related(kube.ContainerID("shop", "worker-1", "app"),
			inventory.PartOf, pod)}, more...)...)
}

func queueIncident(evidence ...detection.Evidence) incident.Incident {
	ctr := kube.ContainerID("shop", "worker-1", "app")
	f := finding(ctr, "OOMKilled")
	f.Evidence = evidence
	return incidentOf(ctr, f)
}

func queueFacts(t *testing.T, s Sources, p incident.Incident) []string {
	t.Helper()
	_, r := planAndRun(t, s, p)
	var out []string
	for _, e := range r.Evidence {
		if e.Kind == incident.FactQueue {
			out = append(out, e.Text)
		}
	}
	return out
}

func kafkaBackend() queueBackend {
	group := map[string]string{"consumergroup": "orders", "topic": "o1"}
	return queueBackend{
		"kafka_consumergroup_lag{": {hourOf(group, 120, 12430)},
		"kafka_consumergroup_members": {hourOf(
			map[string]string{"consumergroup": "orders"}, 2, 0)},
	}
}

func TestQueueNumbersOfAConfiguredGroup(t *testing.T) {
	s := Sources{Model: queueModel(t, "group=orders"),
		Metrics: kafkaBackend().run}

	got := queueFacts(t, s, queueIncident())

	require.Len(t, got, 1)
	assert.Equal(t, "Consumer group orders on topic o1, named in the "+
		"configuration of worker: 12430 messages waiting, "+
		"120 one hour earlier, 0 consumers", got[0])
}

func TestQueueNumbersOfAQueueNamedInAnError(t *testing.T) {
	q := map[string]string{"queue": "jobs", "vhost": "/"}
	s := Sources{Model: queueModel(t, ""), Metrics: queueBackend{
		"_queue_messages_ready":   {hourOf(q, 40, 5000)},
		"_queue_messages_unacked": {hourOf(q, 0, 12)},
		"_queue_consumers":        {hourOf(q, 1, 1)},
	}.run}

	got := queueFacts(t, s, queueIncident(detection.Evidence{
		Label: "error", Value: "NOT_FOUND - no queue 'jobs'"}))

	require.Len(t, got, 1)
	assert.Equal(t, "Queue jobs, named in the error of worker: 5000 "+
		"messages ready, 12 unacked, 40 one hour earlier, 1 consumer",
		got[0])
}

func TestQueueNumbersOfAKEDATrigger(t *testing.T) {
	so := inventory.NewEntityID(
		"keda.sh", "scaledobject", "shop", "worker")
	m := queueModel(t, "", observed(so, map[string]inventory.Value{
		kube.AttrScaleTarget: inventory.Text("deployment/worker"),
		kube.AttrQueueNames:  inventory.Text("group=orders topic=o1")}))
	s := Sources{Model: m, Metrics: kafkaBackend().run}

	got := queueFacts(t, s, queueIncident())

	require.Len(t, got, 1)
	assert.Contains(t, got[0], "named in the KEDA trigger of worker")
}

func TestQueueSaysNothing(t *testing.T) {
	group := map[string]string{"consumergroup": "orders", "topic": "o1"}
	tests := []struct {
		name    string
		names   string
		backend queueBackend
	}{
		{"no tie", "", kafkaBackend()},
		{"healthy queue", "group=orders", queueBackend{
			"kafka_consumergroup_lag{": {hourOf(group, 9000, 0)}}},
		{"unknown to the backend", "group=orders", queueBackend{}},
		{"stale sample", "group=orders", queueBackend{
			"kafka_consumergroup_lag{": {{Labels: group,
				Points: []observe.Point{{Value: 9,
					At: investigatedAt.Add(-time.Hour)}}}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Sources{Model: queueModel(t, tt.names),
				Metrics: tt.backend.run}
			_, r := planAndRun(t, s, queueIncident())
			assert.Empty(t, sectionsOf(r, incident.CheckMetricsQueue))
			for _, e := range r.Evidence {
				assert.NotEqual(t, incident.FactQueue, e.Kind)
			}
		})
	}
}

func TestQueueQueriesAreBoundedToTheName(t *testing.T) {
	q := queueSources[0]
	assert.Equal(t, `sum by (consumergroup, topic)(max by (consumergroup, `+
		`topic, partition)(kafka_consumergroup_lag{consumergroup="a\""} `+
		`>= 0))`, q.query(q.waiting, `a"`))
	rabbit := queueSources[len(queueSources)-1]
	assert.Contains(t, rabbit.query(rabbit.waiting, "jobs"),
		`_queue_messages_ready",queue="jobs"} >= 0`)
}
