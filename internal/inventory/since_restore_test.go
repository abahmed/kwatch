package inventory

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var clockStart = time.Date(2026, 10, 7, 10, 0, 0, 0, time.UTC)

// savedReadyClock is the clock of pod api-0 that went not ready at two
// minutes and back at three, saved and loaded the way a state file
// does.
func savedReadyClock(t *testing.T) []EntityClock {
	t.Helper()
	m := NewModel(Options{})
	id := CoreID("pod", "shop", "api-0")
	observeBool(m, id, clockStart, true)
	observeBool(m, id, clockStart.Add(2*time.Minute), false)
	observeBool(m, id, clockStart.Add(3*time.Minute), true)
	data, err := json.Marshal(m.ExportClocks([]EntityID{id}, time.Time{}))
	require.NoError(t, err)
	var out []EntityClock
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

// An attribute whose first value after a restart is the value saved
// keeps its saved Since and Flips, and the entity its first sighting.
func TestRestoredClockKeepsSinceOfSameValue(t *testing.T) {
	m := NewModel(Options{})
	restart := clockStart.Add(5 * time.Minute)
	require.Equal(t, 1, m.RestoreClocks(savedReadyClock(t),
		restart.Add(10*time.Minute)))
	id := CoreID("pod", "shop", "api-0")
	observeBool(m, id, restart, true)

	entity, _ := m.Entity(id)
	ready, _ := entity.Attribute("ready")
	assert.Equal(t, clockStart.Add(3*time.Minute), ready.Since)
	assert.Equal(t, []time.Time{clockStart.Add(2 * time.Minute),
		clockStart.Add(3 * time.Minute)}, ready.Flips)
	assert.Equal(t, clockStart, entity.FirstSeen)
}

// A value that changed while kwatch was down starts at the restart:
// the state it says is new.
func TestRestoredClockIgnoresChangedValue(t *testing.T) {
	m := NewModel(Options{})
	restart := clockStart.Add(5 * time.Minute)
	m.RestoreClocks(savedReadyClock(t), restart.Add(10*time.Minute))
	id := CoreID("pod", "shop", "api-0")
	observeBool(m, id, restart, false)

	entity, _ := m.Entity(id)
	ready, _ := entity.Attribute("ready")
	assert.Equal(t, restart, ready.Since)
	assert.Empty(t, ready.Flips)
}

// The saved clocks apply only to observations before their bound, and
// only to the first value of each attribute.
func TestRestoredClockEndsAtItsBound(t *testing.T) {
	m := NewModel(Options{})
	restart := clockStart.Add(5 * time.Minute)
	m.RestoreClocks(savedReadyClock(t), restart)
	id := CoreID("pod", "shop", "api-0")
	observeBool(m, id, restart, true)

	entity, _ := m.Entity(id)
	ready, _ := entity.Attribute("ready")
	assert.Equal(t, restart, ready.Since, "the bound is over")
}

// A different object under the same name gets no saved clock.
func TestRestoredClockNeedsTheSameObject(t *testing.T) {
	m := NewModel(Options{})
	restart := clockStart.Add(5 * time.Minute)
	saved := savedReadyClock(t)
	saved[0].UID = "uid-old"
	m.RestoreClocks(saved, restart.Add(time.Minute))
	id := CoreID("pod", "shop", "api-0")
	_, _ = m.Apply(Observation{Kind: Observed, Source: "k8s", At: restart,
		Entity: id, UID: "uid-new",
		Attributes: map[string]Value{"ready": Bool(true)}})

	entity, _ := m.Entity(id)
	ready, _ := entity.Attribute("ready")
	assert.Equal(t, restart, ready.Since)
	assert.Equal(t, restart, entity.FirstSeen)
}

// The export keeps the asked entities and the recently changed ones,
// the newest first, and stops at MaxClockAttrs attributes.
func TestExportClocksIsBounded(t *testing.T) {
	m := NewModel(Options{})
	attrs := map[string]Value{}
	for i := range 100 {
		attrs[fmt.Sprintf("a%03d", i)] = Text("x")
	}
	n := MaxClockAttrs/100 + 5
	for i := range n {
		id := CoreID("pod", "shop", fmt.Sprintf("api-%04d", i))
		_, _ = m.Apply(Observation{Kind: Observed, Source: "spec",
			At: clockStart, Entity: id, Attributes: attrs})
		observeBool(m, id, clockStart.Add(time.Duration(i)*time.Second),
			true)
		observeBool(m, id, clockStart.Add(time.Hour), false)
	}
	quiet := CoreID("pod", "shop", "quiet")
	observeBool(m, quiet, clockStart, true)

	out := m.ExportClocks(nil, clockStart.Add(30*time.Minute))
	total := 0
	for _, c := range out {
		total += len(c.Attrs)
		assert.NotEqual(t, quiet, c.Entity, "unchanged and not asked")
	}
	assert.LessOrEqual(t, total, MaxClockAttrs)
	assert.Less(t, len(out), n)
	assert.Len(t, m.ExportClocks([]EntityID{quiet}, clockStart.Add(
		2*time.Hour)), 1, "an asked entity is kept")
}
