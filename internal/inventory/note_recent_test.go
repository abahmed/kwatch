package inventory

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// sightings records notes without an origin, a minute apart, and returns
// how many occurrences the model counts.
func sightings(t *testing.T, counts ...int) int {
	t.Helper()
	m := NewModel(Options{})
	id := CoreID("order", "ops", "service-a")
	start := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	for i, count := range counts {
		at := start.Add(time.Duration(i) * time.Minute)
		m.Apply(Observation{Kind: Noted, Source: "test", At: at, Entity: id,
			Note: Note{At: at, Source: "s", Reason: "Failed", Count: count}})
	}
	notes := m.Notes(id, start)
	assert.Len(t, notes, 1)
	return notes[0].CountSince(start)
}

func TestNoteSightingCountingUpIsOneOccurrence(t *testing.T) {
	assert.Equal(t, 2, sightings(t, 1, 2))
}

func TestNoteSeparateSightingsAddUp(t *testing.T) {
	assert.Equal(t, 3, sightings(t, 1, 1, 1))
}

// The same Event delivered twice (a re-list, a retry) is one sighting:
// the second delivery adds no occurrence.
func TestNoteRedeliveredSightingIsNotCountedTwice(t *testing.T) {
	m := NewModel(Options{})
	id := CoreID("order", "ops", "service-a")
	at := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	for range 2 {
		m.Apply(Observation{Kind: Noted, Source: "test", At: at,
			Entity: id, Note: Note{At: at, Source: "s", Reason: "Failed",
				Count: 1}})
	}
	notes := m.Notes(id, at)
	assert.Len(t, notes, 1)
	assert.Equal(t, 1, notes[0].CountSince(at))
}

// originSightings records sightings of one Event object, a minute
// apart from start, and returns its note.
func originSightings(t *testing.T, start time.Time, counts ...int) Note {
	t.Helper()
	m := NewModel(Options{})
	id := CoreID("node", "", "node-a")
	for i, count := range counts {
		at := start.Add(time.Duration(i) * time.Minute)
		m.Apply(Observation{Kind: Noted, Source: "test", At: at, Entity: id,
			Note: Note{At: at, Source: "s", Reason: "Failed", Count: count,
				Origin: "event-a"}})
	}
	notes := m.Notes(id, time.Time{})
	assert.Len(t, notes, 1)
	return notes[0]
}

// An Event that counted up for hours adds only what it added inside
// the window, counted from its first sighting there.
func TestNoteTallyCountsAnEventFromItsFirstSightingInTheWindow(t *testing.T) {
	start := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	counts := []int{199}
	for i := 1; i <= 90; i++ {
		counts = append(counts, 199+i)
	}
	note := originSightings(t, start, counts...)
	now := start.Add(90 * time.Minute)
	got := note.TallySince(now.Add(-15 * time.Minute))
	assert.Equal(t, Tally{Count: 16, First: now.Add(-15 * time.Minute),
		Last: now}, got)
	hour := note.TallySince(now.Add(-time.Hour))
	assert.LessOrEqual(t, hour.Count, 61)
	assert.GreaterOrEqual(t, hour.Count, 46,
		"quarter-hour steps keep most of an hour")
	assert.Equal(t, 1, note.CountSince(now))
	assert.LessOrEqual(t, len(note.Recent[0].Steps), 24)
}

// A report first seen inside the window counts in full; a count above
// one on its first sighting has occurrences of a time not known.
func TestNoteTallyOfAReportFirstSeenInTheWindow(t *testing.T) {
	start := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	fresh := originSightings(t, start, 1, 2, 3)
	assert.Equal(t, Tally{Count: 3, First: start,
		Last: start.Add(2 * time.Minute)}, fresh.TallySince(start))
	old := originSightings(t, start, 40)
	assert.Equal(t, Tally{Count: 40, First: start, Last: start,
		Earlier: true}, old.TallySince(start))
}
