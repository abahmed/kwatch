package pipeline

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// probeNote files a probe failure on the container, the way the kubelet
// writes it (field path spec.containers{app}).
func (r *samplerRig) probeNote(
	c inventory.EntityID, origin, topic string, count int, at time.Duration,
) {
	r.apply(inventory.Observation{Kind: inventory.Noted, Entity: c,
		At: timelineAt(at), Note: inventory.Note{
			Reason: "Unhealthy", Warning: true, Count: count, Topic: topic,
			Message: topic + " probe failed", Origin: origin,
			At: timelineAt(at)}})
}

// The kubelet files probe events on the container. The workload learns
// them, not the container, and two Event objects of one reason (the
// readiness and the liveness one) each add only their own new
// occurrences, each to the rate of its probe.
func TestBaselineSamplerLearnsContainerWarningsOnTheWorkload(t *testing.T) {
	r := newSamplerRig(t)
	c := r.container()
	// Ten readiness and ten liveness failures in hour 0, from the counts
	// 200 and 20 the two Events already had.
	r.probeNote(c, "r1", "readiness", 200, 0)
	r.probeNote(c, "l1", "liveness", 20, time.Second)
	for i := 1; i <= 10; i++ {
		at := time.Duration(i) * time.Minute
		r.probeNote(c, "r1", "readiness", 200+i, at)
		r.probeNote(c, "l1", "liveness", 20+i, at+time.Second)
	}
	r.observe(r.deploy, nil)
	r.apply(inventory.Observation{Kind: inventory.Observed, Entity: r.deploy,
		At: timelineAt(2 * time.Hour), Attributes: map[string]inventory.Value{
			kube.AttrTemplateHash: inventory.Text("v1")}})

	for _, topic := range []string{"readiness", "liveness"} {
		metric := inventory.WarningMetric(
			inventory.WarningTopic("Unhealthy", topic))
		stat, ok := r.model.Baselines().Stat(r.deploy, metric)
		require.True(t, ok, "the Deployment learns its containers' "+topic)
		assert.Equal(t, []float64{11, 0}, stat.Recent,
			"ten failures and the Event's first sighting, then a quiet hour")
		_, own := r.model.Baselines().Stat(c, metric)
		assert.False(t, own, "a container keeps no baseline of its own")
	}
	assert.Empty(t, r.model.Baselines().TakeDirty()[c.String()])
}

// A long-lived object sees many Event objects come and go: the counts
// the sampler keeps for it stay bounded.
func TestBaselineSamplerBoundsTheReportsOfOneEntity(t *testing.T) {
	r := newSamplerRig(t)
	for i := range 3 * maxWarningReports {
		r.apply(inventory.Observation{Kind: inventory.Noted, Entity: r.pod,
			At: timelineAt(time.Duration(i) * time.Second),
			Note: inventory.Note{Reason: "BackOff", Warning: true, Count: 1,
				Origin: "event-" + strconv.Itoa(i)}})
	}
	assert.Len(t, r.sampler.warnings[r.pod], maxWarningReports)
}
