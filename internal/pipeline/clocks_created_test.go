package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The change history persists no creation of a pod or a custom
// resource. The recent ones are saved with the detection clocks and,
// after a short downtime, come back with their time and actor: a
// failure the run before blamed on one is explained the same way after
// the restart. A creation the history persists, or an older one, is
// not saved twice.
func TestRecentCreationsComeBackWithTheClocks(t *testing.T) {
	pod := inventory.CoreID(kube.KindPod, "shop", "api-1")
	chaos := inventory.EntityID{Group: "chaos.example.com",
		Kind: "podchaos", Namespace: "shop", Name: "api-down"}
	svc := inventory.CoreID(kube.KindService, "shop", "api")
	old := inventory.CoreID(kube.KindPod, "shop", "api-0")
	before := newHarnessWith(t, restartBase.Add(-2*time.Hour), nil)
	for _, c := range []struct {
		id  inventory.EntityID
		ago time.Duration
	}{{pod, 10 * time.Minute}, {chaos, 5 * time.Minute},
		{svc, 5 * time.Minute}, {old, 2 * time.Hour}} {
		_, err := before.engine.deps.Model.Apply(inventory.Observation{
			Kind: inventory.Changed, Source: "test",
			At: restartBase.Add(-c.ago), Entity: c.id,
			Change: inventory.Change{Created: true, Actor: "alice"}})
		require.NoError(t, err)
	}
	state := before.engine.exportClocks(restartBase.Add(-time.Minute))
	var saved []inventory.EntityID
	for _, c := range state.Created {
		saved = append(saved, c.Entity)
	}
	assert.Equal(t, []inventory.EntityID{pod, chaos}, saved)

	h := restartWithClocks(t, *state)
	h.engine.startHistory()
	t.Cleanup(func() { h.engine.storage.history.askStop() })
	for _, id := range []inventory.EntityID{pod, chaos} {
		got := h.engine.deps.Model.Changes(id, time.Time{})
		require.Len(t, got, 1, "%s", id)
		assert.True(t, got[0].Created)
		assert.Equal(t, "alice", got[0].Actor)
	}
}

// After a downtime longer than maxClockGap the clocks, and the
// creations with them, are not restored.
func TestCreationsStayBehindAfterALongDowntime(t *testing.T) {
	pod := inventory.CoreID(kube.KindPod, "shop", "api-1")
	state := savedClocks(maxClockGap + time.Minute)
	state.Created = []inventory.Change{{Entity: pod, Created: true,
		At: state.SavedAt.Add(-time.Minute)}}

	h := restartWithClocks(t, state)
	h.engine.startHistory()
	t.Cleanup(func() { h.engine.storage.history.askStop() })
	assert.Empty(t, h.engine.deps.Model.Changes(pod, time.Time{}))
}
