package inventory

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var tombstoneNow = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

// tombstone observes id and removes it again at gone.
func tombstone(t *testing.T, m *Model, id EntityID, gone time.Time) {
	t.Helper()
	_, err := m.Apply(Observation{Kind: Observed, Source: "k8s",
		At: gone.Add(-time.Minute), Entity: id})
	assert.NoError(t, err)
	_, err = m.Apply(Observation{Kind: Gone, Source: "k8s", At: gone,
		Entity: id})
	assert.NoError(t, err)
}

// pruneAsApplication prunes as the application does: notes kept 2 h,
// changes ChangeRetention.
func pruneAsApplication(m *Model) {
	m.PruneKeeping(tombstoneNow.Add(-2*time.Hour),
		tombstoneNow.Add(-ChangeRetention))
}

func tombstoneKept(m *Model, id EntityID) bool {
	_, ok := m.records[id]
	return ok
}

func TestPodTombstonesExpireWithNotesNotWithChanges(t *testing.T) {
	m := NewModel(Options{})
	old := tombstoneNow.Add(-3 * time.Hour)
	pod := CoreID("pod", "app", "web-1")
	container := CoreID("container", "app", "web-1/main")
	node := CoreID("node", "", "node-1")
	deployment := CoreID("deployment", "app", "web")
	for _, id := range []EntityID{pod, container, node, deployment} {
		tombstone(t, m, id, old)
	}

	pruneAsApplication(m)

	assert.False(t, tombstoneKept(m, pod), "pod tombstone outlived 2 h")
	assert.False(t, tombstoneKept(m, container))
	assert.True(t, tombstoneKept(m, node), "node keeps the day")
	assert.True(t, tombstoneKept(m, deployment), "workload keeps the day")
}

func TestRecentPodTombstoneStaysAnswerable(t *testing.T) {
	m := NewModel(Options{})
	pod := CoreID("pod", "app", "web-1")
	tombstone(t, m, pod, tombstoneNow.Add(-time.Hour))

	pruneAsApplication(m)

	assert.True(t, tombstoneKept(m, pod))
	assert.Equal(t, 1, m.Stats().PodTombstones)
}

func TestPodTombstoneCapDropsTheOldestFirst(t *testing.T) {
	m := NewModel(Options{})
	extra := 7
	node := CoreID("node", "", "node-1")
	tombstone(t, m, node, tombstoneNow.Add(-90*time.Minute))
	for i := range MaxPodTombstones + extra {
		gone := tombstoneNow.Add(-time.Duration(MaxPodTombstones+extra-i) *
			time.Millisecond * 10)
		tombstone(t, m, CoreID("pod", "app", fmt.Sprintf("p-%d", i)), gone)
	}

	pruneAsApplication(m)

	assert.Equal(t, MaxPodTombstones, m.Stats().PodTombstones)
	for i := range MaxPodTombstones + extra {
		id := CoreID("pod", "app", fmt.Sprintf("p-%d", i))
		assert.Equal(t, i >= extra, tombstoneKept(m, id), "pod %d", i)
	}
	assert.True(t, tombstoneKept(m, node), "the cap spares nodes")
}

func TestHeldAndPinnedPodTombstonesSurviveAgeAndCap(t *testing.T) {
	m := NewModel(Options{})
	old := tombstoneNow.Add(-5 * time.Hour)
	held := CoreID("pod", "app", "held")
	pinned := CoreID("pod", "app", "pinned")
	other := CoreID("pod", "app", "other")
	for _, id := range []EntityID{held, pinned, other} {
		tombstone(t, m, id, old)
	}
	m.records[pinned].pinned = true
	m.HoldTombstones([]EntityID{held})

	pruneAsApplication(m)

	assert.True(t, tombstoneKept(m, held), "named by an open incident")
	assert.True(t, tombstoneKept(m, pinned), "pinned history")
	assert.False(t, tombstoneKept(m, other))

	m.HoldTombstones(nil)
	pruneAsApplication(m)
	assert.False(t, tombstoneKept(m, held), "released with the incident")
}

func TestCapSkipsAPodThatCameBack(t *testing.T) {
	m := NewModel(Options{})
	pod := CoreID("pod", "app", "web-0")
	tombstone(t, m, pod, tombstoneNow.Add(-time.Hour))
	_, err := m.Apply(Observation{Kind: Observed, Source: "k8s",
		At: tombstoneNow, Entity: pod})
	assert.NoError(t, err)

	// The pod was listed as the oldest tombstone before it came back.
	gone := []goneRef{{id: pod, at: tombstoneNow.Add(-time.Hour)}}
	for range MaxPodTombstones {
		gone = append(gone, goneRef{at: tombstoneNow})
	}
	m.capTombstones(gone, MaxPodTombstones, nil)

	assert.True(t, m.Exists(pod), "a present pod is never evicted")
}
