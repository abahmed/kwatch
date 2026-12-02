package scenarios

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/replay"
)

// lateOnsetWorkloads failed two hours before their node pool did.
var lateOnsetWorkloads = []string{"service-a", "worker"}

// poolIncident is the incident rooted at the late pool.
func poolIncident(t *testing.T, result replay.Result) incident.Incident {
	t.Helper()
	for _, p := range result.Incidents {
		if p.Root.String() == "nodepool//"+latePool {
			return p
		}
	}
	require.Fail(t, "no incident of the pool", pageTexts(result))
	return incident.Incident{}
}

// A node pool that starts failing two hours after two workloads on it
// did explains its own new failures, not theirs: neither workload's
// failures join the pool's incident, nor do its messages name them,
// even when their pods were recreated on the pool's failing nodes.
func TestPoolDoesNotTakeOverOlderFailures(t *testing.T) {
	result := replayNamed(t, "old-failures-before-pool-fails")
	pool := poolIncident(t, result)
	for key := range pool.Members {
		for _, name := range lateOnsetWorkloads {
			assert.False(t, strings.HasPrefix(key.Entity.Name, name),
				"%s joined the pool's incident", key.Entity)
		}
	}
	for i, m := range result.Messages {
		if result.Decisions[i].Incident.ID != pool.ID {
			continue
		}
		text := notification.Text(m)
		for _, name := range lateOnsetWorkloads {
			assert.NotContains(t, text, name+" in web", text)
		}
	}
}
