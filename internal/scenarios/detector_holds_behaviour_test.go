package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection/reasons"
)

// A node stall that moves from memory to CPU, or that nobody can read
// for a few minutes, is one stall: one incident, never resolved and
// opened again in between (before: the CPU stall was hidden behind the
// memory stall's clearing hold and the blind kubelet ended the memory
// stall, so each run reported the node twice).
func TestNodeStallStaysOneIncident(t *testing.T) {
	for _, name := range []string{
		"node-stall-moves-to-cpu", "node-stall-kubelet-blind",
	} {
		t.Run(name, func(t *testing.T) {
			got := reportedIncidents(replayNamed(t, name))
			require.Len(t, got, 1)
			assert.Equal(t, "node//n1", got[0].Root)
		})
	}
}

// Two runs failed and the third is still running: nothing says the
// last three runs failed (before: the running run was counted as the
// third failure, and the incident's timeline said so).
func TestRunningCronRunIsNotAFailure(t *testing.T) {
	result := replayNamed(t, "cron-running-run-not-failed")
	require.NotEmpty(t, result.Decisions)
	timelines := result.Incidents
	for _, d := range result.Decisions {
		timelines = append(timelines, d.Incident)
	}
	for _, p := range timelines {
		for _, f := range p.Members {
			assert.NotEqual(t, reasons.CronJobRepeatedFailure, f.Reason)
		}
		for _, e := range p.Timeline {
			assert.NotContains(t, e.Text, "scheduled runs failed",
				"at %s", e.At)
		}
	}
}
