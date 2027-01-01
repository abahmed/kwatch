package scenarios

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/replay"
)

// The new node's network stays down past its warm-up, so the node is the
// cause. Then its agent comes up and the pods start and fail for reasons
// of their own for hours. The node stops being their cause soon after:
// app-b and app-c are told on their own within minutes of app-a, not
// hours, and no message after that blames the node, says it was down or
// says it keeps crashing.
func TestNodeStuckThenOwnFailuresLetsTheNodeGo(t *testing.T) {
	log := scenario{build: func(c *cluster) {
		buildWarmUp(c, warmUpLate)
	}}.generate(scenarioStart, "")
	result := replayLog(t, log, replay.Options{Tail: 30 * time.Minute})

	first := firstMessageOf(result)
	ownA, okA := first["deployment/shop/app-a"]
	ownB, okB := first["deployment/shop/app-b"]
	require.True(t, okA && okB, "app-a and app-b are told on their own")
	assert.LessOrEqual(t, ownB.Sub(ownA), 15*time.Minute,
		"app-b left the node's incident late")

	blamed := false
	for i, m := range result.Messages {
		text := notification.Text(m)
		if result.Times[i].Before(ownA) {
			blamed = blamed || strings.Contains(text,
				"node n3 cannot set up the pods it is given")
			continue
		}
		assert.NotContains(t, text, "because node n3")
		for _, claim := range []string{"keeps crashing", "is down",
			"is ready again"} {
			assert.NotContains(t, text, claim)
		}
	}
	assert.True(t, blamed, "the node is the cause while it is stuck")
}

// firstMessageOf is when the first message of each incident root went out.
func firstMessageOf(result replay.Result) map[string]time.Time {
	out := map[string]time.Time{}
	for i, d := range result.Decisions {
		root := d.Incident.Root.String()
		if _, ok := out[root]; !ok && i < len(result.Times) {
			out[root] = result.Times[i]
		}
	}
	return out
}
