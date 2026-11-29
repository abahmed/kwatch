package announce

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
)

// A problem that began while the previous session was still watching
// was seen before the restart and told to nobody: it is not held for
// the restart message, and goes out as it would have without the
// restart (here at once; a roll-up or digest may take it in later).
func TestProblemSeenBeforeTheRestartIsNotHeldForIt(t *testing.T) {
	c, sent := foldHarness()
	c.env.Restart = Restart{At: foldNow, Down: time.Minute,
		Reason: "deployment_rollout"}
	c.Startup.WarmAt = foldNow.Add(10 * time.Minute)
	seen := oldFinding(foldNow.Add(-30 * time.Minute))

	rest, _ := c.CollectStartup(context.Background(), foldNow,
		[]incident.Decision{seen})
	require.Len(t, rest, 1, "the announcement was held")
	assert.Empty(t, c.Startup.Warm)
	assert.Empty(t, *sent)
}

// One that began while kwatch was down is held as before: kwatch only
// just looked.
func TestProblemBegunWhileDownIsHeldForTheRestart(t *testing.T) {
	c, _ := foldHarness()
	c.env.Restart = Restart{At: foldNow, Down: 2 * time.Hour,
		Reason: "deployment_rollout"}
	c.Startup.WarmAt = foldNow.Add(10 * time.Minute)
	unseen := oldFinding(foldNow.Add(-time.Hour))

	rest, _ := c.CollectStartup(context.Background(), foldNow,
		[]incident.Decision{unseen})
	assert.Empty(t, rest)
	assert.Len(t, c.Startup.Warm, 1)
}
