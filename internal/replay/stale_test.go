package replay

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestStaleWindowIsStaleOnlyInsideTheWindow(t *testing.T) {
	from := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	w := &StaleWindow{From: from, To: from.Add(5 * time.Minute)}
	now := from.Add(-time.Second)
	w.bind(func() time.Time { return now })

	assert.True(t, w.Fresh("pod"), "before the gap")
	now = from
	assert.False(t, w.Fresh("pod"), "the gap starts at From")
	now = from.Add(5*time.Minute - time.Nanosecond)
	assert.False(t, w.Fresh("pod"))
	now = from.Add(5 * time.Minute)
	assert.True(t, w.Fresh("pod"), "resynced at To")
}

func TestStaleWindowKindsAndNil(t *testing.T) {
	from := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	w := &StaleWindow{From: from, To: from.Add(time.Hour),
		Kinds: []inventory.Kind{"pod"}}
	assert.True(t, w.Fresh("pod"), "no clock bound yet")
	w.bind(func() time.Time { return from.Add(time.Minute) })
	assert.False(t, w.Fresh("pod"))
	assert.True(t, w.Fresh("node"), "other kinds are fresh")

	var none *StaleWindow
	assert.True(t, none.Fresh("pod"))
}

func TestStaleWindowResyncedOnceTheClockReachesTo(t *testing.T) {
	from := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	w := &StaleWindow{From: from, To: from.Add(time.Hour)}
	assert.Empty(t, w.Resynced(), "no clock bound yet")
	now := from.Add(time.Minute)
	w.bind(func() time.Time { return now })
	assert.Empty(t, w.Resynced(), "still stale")
	now = from.Add(time.Hour)
	assert.Equal(t, []time.Time{w.To}, w.Resynced())

	var none *StaleWindow
	assert.Empty(t, none.Resynced())
}
