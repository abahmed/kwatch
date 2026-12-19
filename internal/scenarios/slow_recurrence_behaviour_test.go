package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
)

// A Deployment OOMKilled about every 45 minutes is one incident. Each
// failure lasts so long that its return has left the flap and chronic
// windows by the time it recovers; only the longer hold of an incident
// back soon after a told resolve (an hour of health) stops a "healthy
// again" and a "failing again" for every cycle (before: 5 resolves and
// 4 "failing again").
// After the first return the incident stays open until the failures
// stop.
func TestSlowRecurrenceStopsChurning(t *testing.T) {
	result := replayNamed(t, "oom-every-45-minutes")

	require.NotEmpty(t, result.Decisions)
	for i, d := range result.Decisions {
		assert.Equal(t, result.Decisions[0].Incident.ID, d.Incident.ID,
			"decision %d", i)
	}
	assert.Len(t, result.Incidents, 1)
	require.Len(t, decisionsOf(result, incident.Announce, ""), 1)
	again := decisionsOf(result, incident.Update, incident.ReasonFailingAgain)
	resolves := decisionsOf(result, incident.Resolve, "")
	require.Len(t, again, 1, "failing again")
	assert.Equal(t, 2, again[0].Incident.RepeatCount)
	require.Len(t, resolves, 2, "resolves")
	assert.Equal(t, incident.Reason("healthy for 3m0s"), resolves[0].Reason,
		"the first resolve is not delayed")
	assert.Equal(t, incident.Reason("healthy for 1h0m0s"), resolves[1].Reason)
	assert.Len(t, result.Messages, 4)
}
