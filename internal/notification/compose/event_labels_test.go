package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// An event says what happened, not what the object can do now: "failed
// to deploy" reports the event, "can't deploy" claims a state.
func TestLoadBalancerEventLabelsReportWhatHappened(t *testing.T) {
	got := shortWhat("Kubernetes reported FailedDeployModel 3 times in 15 minutes")

	assert.Contains(t, got, "failed to deploy its load balancer")
	assert.NotContains(t, got, "can't")
}

// An unusual event's summary dates its events; the short form keeps the
// times.
func TestShortWhatKeepsTheTimesOfTheEvents(t *testing.T) {
	const head = "Kubernetes reported TaskHung "
	for _, c := range []struct{ summary, want string }{
		{"5 times between 10:58 and 11:06 UTC",
			"TaskHung ×5, 10:58–11:06 UTC"},
		{"40 times, the last at 10:02 UTC",
			"TaskHung ×40, last at 10:02 UTC"},
		{"3 times in the last quarter hour", "TaskHung ×3 in 15 min"},
	} {
		assert.Equal(t, c.want, shortWhat(head+c.summary))
	}
}
