package detection

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

// keptDetector raises one finding while raised is set, read from an
// event last seen at seen.
type keptDetector struct {
	raised *bool
	seen   *time.Time
}

func (keptDetector) Name() string            { return "kept" }
func (keptDetector) Kinds() []inventory.Kind { return []inventory.Kind{"Pod"} }
func (d keptDetector) Detect(ctx Context, _ inventory.Entity) []Finding {
	if !*d.raised {
		return nil
	}
	return []Finding{{Reason: "r", Since: ctx.KeptSince("since/r", *d.seen)}}
}

// A raised finding keeps the start it was first raised with, also
// across a restart, and begins anew once it cleared. It is no wait:
// Watching leaves it out.
func TestKeptSinceKeepsTheFirstStart(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	model := inventory.NewModel(inventory.Options{})
	id := inventory.EntityID{Kind: "Pod", Namespace: "ns", Name: "p"}
	_, _ = model.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: start, Entity: id})
	raised, seen := true, start
	d := keptDetector{raised: &raised, seen: &seen}
	r := NewRegistry(nil, d)
	r.Evaluate(model, start, id)
	assert.False(t, r.Watching(id), "a raised finding is no wait")

	seen = start.Add(time.Minute)
	got := r.Evaluate(model, seen, id).Findings
	assert.Equal(t, start, got[0].Since)

	restarted := NewRegistry(nil, d)
	restarted.RestoreOnsets(r.ExportOnsets())
	got = restarted.Evaluate(model, seen, id).Findings
	assert.Equal(t, start, got[0].Since, "kept across a restart")
	assert.False(t, restarted.Watching(id))

	raised = false
	restarted.Evaluate(model, seen, id)
	raised, seen = true, start.Add(2*time.Minute)
	got = restarted.Evaluate(model, seen, id).Findings
	assert.Equal(t, seen, got[0].Since, "a new finding begins anew")
}
