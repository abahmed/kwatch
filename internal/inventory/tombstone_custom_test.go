package inventory

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func customID(kind, name string) EntityID {
	return EntityID{Group: "ops.example.io", Kind: Kind(kind),
		Namespace: "app", Name: name}
}

// churnKind deletes n objects of a custom kind an hour ago.
func churnKind(t *testing.T, m *Model, kind string, n int) []EntityID {
	t.Helper()
	ids := make([]EntityID, n)
	for i := range ids {
		ids[i] = customID(kind, fmt.Sprintf("o-%d", i))
		tombstone(t, m, ids[i], tombstoneNow.Add(-time.Hour))
	}
	return ids
}

func TestChurningCustomTombstonesExpireWithNotes(t *testing.T) {
	m := NewModel(Options{})
	churn := churnKind(t, m, "request", ChurnThreshold+1)
	old := tombstoneNow.Add(-3 * time.Hour)
	oldChurn := customID("request", "old")
	tombstone(t, m, oldChurn, old)

	pruneAsApplication(m)

	assert.False(t, tombstoneKept(m, oldChurn), "churning kind, 3 h old")
	assert.True(t, tombstoneKept(m, churn[0]), "recent one stays")
}

func TestAuthoredCustomTombstonesKeepTheDay(t *testing.T) {
	m := NewModel(Options{})
	churnKind(t, m, "request", ChurnThreshold+1)
	policy := customID("policy", "default")
	tombstone(t, m, policy, tombstoneNow.Add(-3*time.Hour))

	pruneAsApplication(m)

	assert.True(t, tombstoneKept(m, policy), "few deletions: not churn")
}

func TestKindAtTheThresholdIsNotChurning(t *testing.T) {
	m := NewModel(Options{})
	churnKind(t, m, "request", ChurnThreshold)
	old := customID("request", "old")
	tombstone(t, m, old, tombstoneNow.Add(-3*time.Hour))

	pruneAsApplication(m)

	assert.True(t, tombstoneKept(m, old))
}

func TestHeldAndPinnedCustomTombstonesSurviveChurnPruning(t *testing.T) {
	m := NewModel(Options{})
	churnKind(t, m, "request", ChurnThreshold+1)
	old := tombstoneNow.Add(-5 * time.Hour)
	held, pinned := customID("request", "held"),
		customID("request", "pinned")
	other := customID("request", "other")
	for _, id := range []EntityID{held, pinned, other} {
		tombstone(t, m, id, old)
	}
	m.records[pinned].pinned = true
	m.HoldTombstones([]EntityID{held})

	pruneAsApplication(m)

	assert.True(t, tombstoneKept(m, held))
	assert.True(t, tombstoneKept(m, pinned))
	assert.False(t, tombstoneKept(m, other))
}

func TestChurningCustomCapDropsTheOldestAndSparesOtherKinds(t *testing.T) {
	m := NewModel(Options{})
	policy := customID("policy", "default")
	tombstone(t, m, policy, tombstoneNow.Add(-90*time.Minute))
	extra := 5
	for i := range MaxChurnTombstones + extra {
		gone := tombstoneNow.Add(-time.Duration(MaxChurnTombstones+extra-i) *
			time.Millisecond * 10)
		tombstone(t, m, customID("request", fmt.Sprintf("r-%d", i)), gone)
	}

	pruneAsApplication(m)

	assert.Equal(t, MaxChurnTombstones+1, m.Stats().CustomTombstones)
	for i := range MaxChurnTombstones + extra {
		id := customID("request", fmt.Sprintf("r-%d", i))
		assert.Equal(t, i >= extra, tombstoneKept(m, id), "request %d", i)
	}
	assert.True(t, tombstoneKept(m, policy))
}

func TestCustomCapSkipsAnObjectThatCameBack(t *testing.T) {
	m := NewModel(Options{})
	id := customID("request", "back")
	tombstone(t, m, id, tombstoneNow.Add(-time.Hour))
	_, err := m.Apply(Observation{Kind: Observed, Source: "k8s",
		At: tombstoneNow, Entity: id})
	assert.NoError(t, err)

	gone := []goneRef{{id: id, at: tombstoneNow.Add(-time.Hour)}}
	for range MaxChurnTombstones {
		gone = append(gone, goneRef{at: tombstoneNow})
	}
	m.capTombstones(gone, MaxChurnTombstones,
		churnSet{{group: "ops.example.io", kind: "request"}: true})

	assert.True(t, m.Exists(id))
}
