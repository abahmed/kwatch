package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The pending rechecks are saved with the clocks, soonest due first.
func TestClocksSaveThePendingRechecks(t *testing.T) {
	h := restartWithClocks(t, savedClocks(time.Minute))
	pod := inventory.CoreID(kube.KindPod, "shop", "api-a")
	waiting := h.engine.storage.newRechecks()
	assert.Empty(t, h.engine.exportClocks(restartBase).Rechecks)

	waiting.schedule(pod, restartBase.Add(10*time.Minute))
	waiting.schedule(restartDeploy, restartBase.Add(time.Minute))
	assert.Equal(t, []recheckClock{
		{Entity: restartDeploy, At: restartBase.Add(time.Minute)},
		{Entity: pod, At: restartBase.Add(10 * time.Minute)},
	}, h.engine.exportClocks(restartBase).Rechecks)
}

// A recheck saved by the previous run is due again after the restart,
// through the state file, so the entity is judged when the run would
// have judged it. An earlier ask of the new run still wins.
func TestRestartRestoresThePendingRechecks(t *testing.T) {
	state := savedClocks(time.Minute)
	due := restartBase.Add(4 * time.Minute)
	state.Rechecks = []recheckClock{{Entity: restartDeploy, At: due}}
	h := restartWithClocks(t, state)

	waiting := h.engine.storage.newRechecks()
	assert.True(t, waiting.next().Equal(due))
	waiting.schedule(restartDeploy, due.Add(10*time.Minute))
	assert.True(t, waiting.next().Equal(due), "the earlier time stays")
	assert.Empty(t, waiting.due(due.Add(-time.Second)))
	assert.Equal(t, []inventory.EntityID{restartDeploy}, waiting.due(due))
	assert.Empty(t, h.engine.storage.restoredRechecks,
		"handed over once")
}

// Clocks saved without rechecks, as an older version writes them, and
// clocks too old to restore bring none back.
func TestRestartWithoutSavedRechecks(t *testing.T) {
	old := savedClocks(maxClockGap + time.Minute)
	old.Rechecks = []recheckClock{{Entity: restartDeploy,
		At: restartBase.Add(time.Minute)}}
	for name, state := range map[string]clockState{
		"saved before rechecks": savedClocks(time.Minute),
		"long downtime":         old,
	} {
		t.Run(name, func(t *testing.T) {
			h := restartWithClocks(t, state)
			assert.True(t, h.engine.storage.newRechecks().next().IsZero())
		})
	}
}

// The rechecks round-trip through the state file's encoding.
func TestClockRechecksRoundTrip(t *testing.T) {
	store := NewIncidentStore(openTempStore(t))
	state := savedClocks(time.Minute)
	state.Rechecks = []recheckClock{{Entity: restartDeploy,
		At: restartBase.Add(time.Minute)}}
	require.NoError(t, store.(clockStore).SaveClocks(state))
	got, found, err := store.(clockStore).LoadClocks()
	require.NoError(t, err)
	require.True(t, found)
	require.Len(t, got.Rechecks, 1)
	assert.Equal(t, restartDeploy, got.Rechecks[0].Entity)
	assert.True(t, got.Rechecks[0].At.Equal(restartBase.Add(time.Minute)))
}

// An export holds at most maxRecheckClocks rechecks, the soonest due.
func TestClockRechecksAreBounded(t *testing.T) {
	r := newRechecks()
	for i := range maxRecheckClocks + 1 {
		id := inventory.CoreID(kube.KindPod, "shop",
			"api-"+time.Duration(i).String())
		r.schedule(id, restartBase.Add(time.Duration(i)*time.Second))
	}
	list := r.export()
	require.Len(t, list, maxRecheckClocks)
	assert.True(t, list[0].At.Equal(restartBase))
	last := restartBase.Add(time.Duration(maxRecheckClocks-1) * time.Second)
	assert.True(t, list[len(list)-1].At.Equal(last))
}
