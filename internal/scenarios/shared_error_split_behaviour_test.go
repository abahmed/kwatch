package scenarios

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// Three services share one error, then two of them log errors of their
// own while all three still fail. The group's failures now have their
// own causes: its end is no recovery. It closes without "healthy
// again", "recovered" or a fix confirmation, it is not watched as a
// recovery, and when it says anything it says that its failures now
// have their own causes and names where they went. Each service's own
// incident tells its real recovery at the end.
func TestSharedErrorGroupSplitsApartWithoutRecovery(t *testing.T) {
	result := replayNamed(t, "shared-error-group-splits-apart")
	group := splitGroup(t, result.Incidents)
	assert.False(t, group.Recovery.Watching, "a split is no recovery")
	recovered := scenarioStart.Add(5*time.Minute + splitShared +
		splitApart)
	for i, d := range result.Decisions {
		at := result.Times[i]
		text := notification.Text(result.Messages[i])
		t.Logf("%s %s %s %s", at.Sub(scenarioStart), d.Reason,
			d.Incident.Root, strings.SplitN(text, "\n", 2)[0])
		if d.Incident.ID != group.ID {
			continue
		}
		assert.NotEqual(t, incident.ReasonFixConfirmed, d.Reason,
			"no fix to confirm at %s", at)
		if d.Action != incident.Resolve {
			continue
		}
		assert.True(t, at.Before(recovered),
			"the group ends when it splits, at %s", at)
		for _, word := range []string{"healthy", "recovered"} {
			assert.NotContains(t, strings.ToLower(text), word,
				"group close at %s", at)
		}
		assert.Contains(t, text, "own causes", "says how it ended")
		assert.Contains(t, text, "service-b", "names where they went")
	}
	healthy := 0
	for _, p := range result.Incidents {
		if p.ID != group.ID && p.Recovery.Watching {
			healthy++
		}
	}
	assert.Equal(t, 3, healthy, "each service recovers on its own")
}

// splitGroup is the incident rooted at the error the services shared.
func splitGroup(t *testing.T, incidents []incident.Incident) incident.Incident {
	t.Helper()
	for _, p := range incidents {
		if p.Root.Kind == explain.KindFailureSignature &&
			p.Root.Name == overnightStore {
			return p
		}
	}
	require.FailNow(t, "no incident rooted at the shared error")
	return incident.Incident{}
}
