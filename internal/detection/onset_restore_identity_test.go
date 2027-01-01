package detection

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// roundTrip passes v through JSON, as the state store does.
func roundTrip[T any](t *testing.T, v T) T {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	var out T
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

// onsetAfterRestart saves the onset of a bad state of pod p (UID
// uid-old) and the pod's clocks, restarts, lists p under uid and
// returns the onset the detector reads.
func onsetAfterRestart(t *testing.T, uid string) (got, restart time.Time) {
	t.Helper()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	id := inventory.EntityID{Kind: "Pod", Namespace: "ns", Name: "p"}
	old := inventory.NewModel(inventory.Options{})
	_, _ = old.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: start, Entity: id, UID: "uid-old"})
	bad := true
	d := &onsetDetector{bad: &bad, firstSeen: start, got: &got}
	before := NewRegistry(nil, d)
	before.Evaluate(old, start.Add(time.Hour), id)
	onsets := roundTrip(t, before.ExportOnsets())
	clocks := roundTrip(t, old.ExportClocks(
		[]inventory.EntityID{id}, time.Time{}))

	restart = start.Add(3 * time.Hour)
	fresh := inventory.NewModel(inventory.Options{})
	fresh.RestoreClocks(clocks, restart.Add(time.Minute))
	_, _ = fresh.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: restart, Entity: id, UID: uid})
	after := NewRegistry(nil, d)
	require.Equal(t, 1, after.RestoreOnsets(onsets))
	d.firstSeen = restart
	after.Evaluate(fresh, restart, id)
	return got, restart
}

// A pod deleted and created again under the same name while kwatch was
// down is a new object: its bad state begins when it is seen, not when
// the old pod's began. The same pod keeps its onset.
func TestRestoredOnsetBelongsToTheSameObject(t *testing.T) {
	got, restart := onsetAfterRestart(t, "uid-new")
	assert.Equal(t, restart, got, "a new pod under the old name")
	got, _ = onsetAfterRestart(t, "uid-old")
	assert.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), got,
		"the same pod")
}

// An onset saved by a release that did not record the first sighting
// is put back as before.
func TestRestoredOnsetWithoutFirstSightingIsKept(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	id := inventory.EntityID{Kind: "Pod", Namespace: "ns", Name: "p"}
	model := inventory.NewModel(inventory.Options{})
	restart := start.Add(time.Hour)
	_, _ = model.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: restart, Entity: id, UID: "uid-new"})
	var saved []OnsetClock
	require.NoError(t, json.Unmarshal([]byte(`[{"Entity":{"Kind":"Pod",`+
		`"Namespace":"ns","Name":"p"},"Key":"bad",`+
		`"At":"2026-01-01T00:00:00Z","Owner":"onset"}]`), &saved))
	bad, got := true, time.Time{}
	d := &onsetDetector{bad: &bad, firstSeen: restart, got: &got}
	r := NewRegistry(nil, d)
	require.Equal(t, 1, r.RestoreOnsets(saved))
	r.Evaluate(model, restart, id)
	assert.Equal(t, start, got)
}
