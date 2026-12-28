package scenarios

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
)

// A fix rollout that fails as before sends nothing of its own; the weekly
// reminder is where the thread reads that it did not end the incident.
func TestReminderSaysTheFixAttemptDidNotEndIt(t *testing.T) {
	t.Parallel()
	result := replayBuilt(t, incident.RemindEvery+time.Hour, func(c *cluster) {
		buildFixOutcome(c, "2.4", missingKeyCrash)
	})
	var updates []incident.Decision
	for _, d := range result.Decisions {
		if d.Action == incident.Update {
			updates = append(updates, d)
		}
	}
	require.Len(t, updates, 1, "only the reminder")
	assert.Equal(t, incident.ReasonReminder, updates[0].Reason)
	last := result.Messages[len(result.Messages)-1]
	assert.Contains(t, last.Note,
		"It did not recover after rollout 15 (alice) on 1 Jan.")
}
