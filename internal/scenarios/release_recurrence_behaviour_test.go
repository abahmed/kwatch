package scenarios

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// The release is blamed for the first kill after it, which begins
// inside the change window. A return that begins hours later is no
// failure the change rules blame on it: from the next return on, no
// decision carries the release as its cause and no message names it
// (before: every return kept the release, and "keeps coming back" said
// "Cause: ... after the 10:55 UTC release").
func TestReleaseIsNotTheCauseOfLaterReturns(t *testing.T) {
	result := replayNamed(t, "oom-recurs-after-release")

	again := decisionsOf(result, incident.Update, incident.ReasonFailingAgain)
	require.Greater(t, len(again), 10, "it keeps coming back for a day")
	first := again[0].Incident
	require.NotNil(t, first.Cause)
	require.NotNil(t, first.Cause.Change, "the first return blames it")
	later := 0
	for i, d := range result.Decisions {
		if !d.Incident.Opened.After(first.Opened) {
			continue
		}
		later++
		if c := d.Incident.Cause; c != nil {
			assert.Nil(t, c.Change, "decision %d at %s", i, result.Times[i])
		}
		assert.False(t, strings.Contains(notification.Text(
			result.Messages[i]), "release of"),
			"message %d at %s names the release", i, result.Times[i])
	}
	assert.Greater(t, later, 10, "later returns were judged")
}
