package explain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// lateStartCallers is timedOutCallers seen by a kwatch that started an
// hour after the failure began: the crash loop of each container is
// stamped with that start, while the pod's readiness change keeps the
// time the cluster dated (podSince minutes after t0). The cache's
// metrics were measured at t0.
func lateStartCallers(f *fixture, podSince int) (Snapshot, inventory.EntityID) {
	started := t0.Add(time.Hour)
	f.now = started.Add(time.Minute)
	_, api, cache := redisFixture(f, 2, 2)
	readyCache(f, cache)
	for _, pod := range api {
		container := containerOf(pod)
		f.failError(container, "CrashLoop", "dial tcp redis:6379: "+
			"i/o timeout")
		f.findings[container][0].Since = started
		f.fail(pod, detection.ModeNotReady, failingH, podSince, "")
	}
	noteMetric(f, kube.SignalThrottle, kube.MetricSaturated, 0.7, 0.02)
	s := f.snapshot()
	s.Started = started
	return s, containerOf(api[0])
}

// After a late start the metrics measured while the failure began still
// speak for it: the pod dates the failure, not the moment kwatch looked.
func TestMetricEvidenceAfterALateStartReadsThePodsStart(t *testing.T) {
	s, effect := lateStartCallers(newFixture(t), 2)
	c, ok := Explain(s).CauseOf(effect)
	if assert.True(t, ok) {
		assert.Equal(t, "deployment/shop/redis", c.Root.String())
		assert.Equal(t, RuleCalledServiceBackendsSaturated, c.Row)
	}
}

// A pod stamped at the start too dates nothing earlier: metrics from
// long before kwatch looked may be about something that ended.
func TestMetricEvidenceAfterALateStartNeedsADatedFailure(t *testing.T) {
	s, effect := lateStartCallers(newFixture(t), 60)
	c, ok := Explain(s).CauseOf(effect)
	assert.False(t, ok && c.Root.Name == "redis", "cause: %+v", c)
}
