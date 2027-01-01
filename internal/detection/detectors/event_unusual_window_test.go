package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// noteFrom records one sighting of an Event object (origin) on id.
func noteFrom(
	m *inventory.Model, id inventory.EntityID, origin string, count int,
	at time.Time,
) {
	m.Apply(inventory.Observation{
		Kind: inventory.Noted, Source: "test", At: at, Entity: id,
		Note: inventory.Note{At: at, Source: "kernel-monitor",
			Reason: "TaskHung", Message: "task blocked for 120 seconds",
			Count: count, Warning: true, Origin: origin},
	})
}

// One Event object has counted up for hours (199, last seen 40 minutes
// ago) and recurs once more now (200). One occurrence falls inside the
// quarter hour, not 200.
func TestUnusualEventCountsOnlyTheOccurrencesInsideTheWindow(t *testing.T) {
	m := newTestModel()
	id := newID(kube.KindNode, "", "n1")
	put(m, id, t0, nil)
	noteFrom(m, id, "event-1", 199, t0.Add(-40*time.Minute))
	noteFrom(m, id, "event-1", 200, t0)

	got := Event{}.Detect(testDetectorContext(m, t0.Add(time.Minute)),
		entityOf(m, id))
	require.Len(t, got, 1)
	assert.NotContains(t, got[0].Summary, "200")
	assert.Equal(t, "Kubernetes reported TaskHung again", got[0].Summary)
}

// An Event counting up inside the window is counted from its first
// sighting there, and the summary dates what it counts, so a digest
// that sends it later still tells the truth.
func TestUnusualEventSummaryDatesTheOccurrences(t *testing.T) {
	m := newTestModel()
	id := newID(kube.KindNode, "", "n1")
	put(m, id, t0, nil)
	noteFrom(m, id, "event-1", 199, t0.Add(-40*time.Minute))
	for i := 1; i <= 5; i++ {
		noteFrom(m, id, "event-1", 199+i,
			t0.Add(time.Duration(2*i)*time.Minute))
	}
	now := t0.Add(11 * time.Minute)
	got := Event{}.Detect(testDetectorContext(m, now), entityOf(m, id))
	require.Len(t, got, 1)
	assert.Equal(t, "Kubernetes reported TaskHung 5 times between "+
		clockOf(t0.Add(2*time.Minute))+" and "+
		clockOf(t0.Add(10*time.Minute))+" UTC", got[0].Summary)
	assert.Equal(t, "5", evidenceOf(got[0], "occurrences"))
}

// An Event first seen with a count above one has occurrences kwatch did
// not see happen: they count, and the summary only dates the last one.
func TestUnusualEventFirstSeenWithACountDatesOnlyTheLast(t *testing.T) {
	m := newTestModel()
	id := newID(kube.KindNode, "", "n1")
	put(m, id, t0, nil)
	noteFrom(m, id, "event-1", 40, t0)
	got := Event{}.Detect(testDetectorContext(m, t0.Add(time.Minute)),
		entityOf(m, id))
	require.Len(t, got, 1)
	assert.Equal(t, "Kubernetes reported TaskHung 40 times, the last at "+
		clockOf(t0)+" UTC", got[0].Summary)
}

func clockOf(at time.Time) string { return at.UTC().Format("15:04") }
