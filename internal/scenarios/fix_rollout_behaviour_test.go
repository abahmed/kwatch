package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
)

// A fix rollout of an incident announced long ago is posted once: the
// thread hears "rollout started", then the resolve, and nothing in
// between while the old pods go and the new ones become ready.
func TestFixRolloutOfAnnouncedIncidentPostsOnce(t *testing.T) {
	result := replayNamed(t, "fix-rollout-works-late")

	require.Len(t, result.Decisions, 3)
	assert.Equal(t, incident.Announce, result.Decisions[0].Action)
	assert.Equal(t, incident.Update, result.Decisions[1].Action)
	assert.Equal(t, incident.ReasonFixAttempt, result.Decisions[1].Reason)
	assert.Equal(t, incident.Resolve, result.Decisions[2].Action)
	assert.Len(t, decisionsOf(result, incident.Update, ""), 1)
}
