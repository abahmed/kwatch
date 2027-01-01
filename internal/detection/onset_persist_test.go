package detection

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A state saved by one registry and restored into a new one keeps its
// onset while it holds, and is forgotten once nothing asks for it.
func TestRestoredOnsetKeepsItsStart(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	model := inventory.NewModel(inventory.Options{})
	id := inventory.EntityID{Kind: "Pod", Namespace: "ns", Name: "p"}
	_, _ = model.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: start, Entity: id})
	bad, got := true, time.Time{}
	d := &onsetDetector{bad: &bad, firstSeen: start, got: &got}
	old := NewRegistry(nil, d)
	old.Evaluate(model, start, id)
	data, err := json.Marshal(old.ExportOnsets())
	require.NoError(t, err)
	var saved []OnsetClock
	require.NoError(t, json.Unmarshal(data, &saved))

	fresh := NewRegistry(nil, d)
	require.Equal(t, 1, fresh.RestoreOnsets(saved))
	restart := start.Add(5 * time.Minute)
	d.firstSeen = restart
	fresh.Evaluate(model, restart, id)
	assert.Equal(t, start, got, "the saved onset")
	assert.True(t, fresh.Watching(id))

	bad = false
	fresh.Evaluate(model, restart.Add(time.Minute), id)
	assert.False(t, fresh.Watching(id), "forgotten once not asked")
}

// The export is bounded, keeping the oldest states: the longest waits.
func TestExportOnsetsIsBounded(t *testing.T) {
	r := NewRegistry(nil)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var list []OnsetClock
	for i := range MaxOnsetClocks + 10 {
		list = append(list, OnsetClock{
			Entity: inventory.EntityID{Kind: "Pod", Namespace: "ns",
				Name: fmt.Sprintf("p%05d", i)},
			Key: "bad", At: start.Add(time.Duration(i) * time.Second)})
	}
	require.Equal(t, len(list), r.RestoreOnsets(list))
	out := r.ExportOnsets()
	require.Len(t, out, MaxOnsetClocks)
	assert.Equal(t, list[0].At, out[0].At, "oldest first")
	assert.Equal(t, list[MaxOnsetClocks-1].At, out[len(out)-1].At,
		"the newest states go")
}
