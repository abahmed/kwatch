package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Once the new node's network agent is up, app-b and app-c fail for a
// reason of their own: their database refuses connections. Each is an
// incident of its own, as in node-stuck-then-own-failures, so the label
// lists them as roots beside app-a. Before, the label named app-a alone
// and the message that told app-b and app-c counted as a wrong cause
// told (the stability ratchet's wrong_cause_told).
func TestWarmUpOwnFailuresAreTheirOwnRoots(t *testing.T) {
	name := "node-agent-warm-up-then-own-failures"
	log, e, result := replayScenario(t, labelledDir, name)

	story := buildStory(e, log, result)
	require.NotEmpty(t, story.Told, "the own failures are told")
	assert.False(t, story.WrongEver(), "a told cause is wrong: %+v",
		story.Told)

	v := judge(e, log, result)
	require.Len(t, v.cases, 3)
	for _, c := range v.cases {
		assert.True(t, c.Correct, "%s is %s", c.Expected, c.Actual)
	}
	assert.Empty(t, v.problems())
}
