package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
)

// A fix rollout of an incident announced long ago posts nothing while
// it runs: the thread hears the resolve, which credits it.
func TestFixRolloutOfAnnouncedIncidentPostsOnlyTheResolve(t *testing.T) {
	result := replayNamed(t, "fix-rollout-works-late")

	require.Len(t, result.Decisions, 2)
	assert.Equal(t, incident.Announce, result.Decisions[0].Action)
	assert.Equal(t, incident.Resolve, result.Decisions[1].Action)
}
