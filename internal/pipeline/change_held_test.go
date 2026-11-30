package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// An open incident blames a claim's creation, a change of a kind the
// history does not persist. After a restart the change is back in the
// model from the incident's own record, once, so the restored cause
// finds it again.
func TestRestartRestoresChangeHeldByOpenIncident(t *testing.T) {
	claim := kube.EntityFor("v1", "PersistentVolumeClaim", "data",
		"cache-0")
	created := inventory.Change{Entity: claim,
		At: restartBase.Add(-5 * time.Minute), Created: true,
		Revision: "1"}
	require.False(t, persistsChange(created),
		"a claim's creation is not in the saved history")
	linked := created
	record := incident.Record{ID: "inc-claim", Root: claim,
		Tier: incident.Notify, State: incident.Open,
		Opened:        created.At.Add(time.Minute),
		Announced:     created.At.Add(2 * time.Minute),
		LinkedChanges: []inventory.Change{linked},
		Cause: &rootcause.CauseRecord{Rule: "claim-no-storage-class",
			Root: claim, Change: &created}}
	h := restartWith(t, []incident.Record{record})

	kept := h.engine.deps.Model.Changes(claim, time.Time{})
	require.Len(t, kept, 1, "the held change is back, once")
	assert.True(t, kept[0].Created)
	assert.True(t, kept[0].At.Equal(created.At))
	assert.Equal(t, []string{"inc-claim"},
		h.engine.storage.history.pinnedBy[claim],
		"the incident's resolve unpins it")
}

// A resolved incident holds nothing back.
func TestRestartLeavesChangesOfResolvedIncidents(t *testing.T) {
	claim := kube.EntityFor("v1", "PersistentVolumeClaim", "data",
		"cache-1")
	created := inventory.Change{Entity: claim,
		At: restartBase.Add(-5 * time.Minute), Created: true}
	record := incident.Record{ID: "inc-done", Root: claim,
		State: incident.Resolved, Opened: created.At,
		Cause: &rootcause.CauseRecord{Root: claim, Change: &created}}
	h := restartWith(t, []incident.Record{record})
	assert.Empty(t, h.engine.deps.Model.Changes(claim, time.Time{}))
}
