package detection

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

// latestDetector raises a failure dated by its latest sign (the last
// kill of a container, say) and, always, a configuration risk. It keeps
// no start itself.
type latestDetector struct {
	raised *bool
	latest *time.Time
}

func (latestDetector) Name() string { return "latest" }

func (latestDetector) Kinds() []inventory.Kind {
	return []inventory.Kind{"Pod"}
}

func (d latestDetector) Detect(_ Context, _ inventory.Entity) []Finding {
	risk := Finding{Reason: "risk", Since: *d.latest, Advisory: true}
	if !*d.raised {
		return []Finding{risk}
	}
	return []Finding{{Reason: "fails", Since: *d.latest}, risk}
}

// A failing finding's first start is saved with the onsets, as the
// tracker keeps it while the finding stays raised: the first look after
// a restart, which reads the failure again from its latest sign, gives
// it that start. Other looks leave the start to the tracker. Once it
// cleared, it begins anew. A configuration risk keeps no start.
func TestFailingFindingKeepsItsStartAcrossARestart(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	model := inventory.NewModel(inventory.Options{})
	id := inventory.EntityID{Kind: "Pod", Namespace: "ns", Name: "p"}
	_, _ = model.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: start, Entity: id})
	raised, latest := true, start
	d := latestDetector{raised: &raised, latest: &latest}
	r := NewRegistry(nil, d)
	r.Evaluate(model, start, id)
	latest = start.Add(45 * time.Second)
	got := sinceOf(r.Evaluate(model, latest, id).Findings)
	assert.Equal(t, latest, got["fails"], "left to the tracker")

	restarted := NewRegistry(nil, d)
	restarted.RestoreOnsets(r.ExportOnsets())
	got = sinceOf(restarted.Evaluate(model, latest, id).Findings)
	assert.Equal(t, start, got["fails"], "kept across a restart")
	assert.Equal(t, latest, got["risk"], "a risk keeps no start")

	raised = false
	restarted.Evaluate(model, latest, id)
	raised, latest = true, start.Add(2*time.Minute)
	got = sinceOf(restarted.Evaluate(model, latest, id).Findings)
	assert.Equal(t, latest, got["fails"], "a new failure begins anew")
}

func sinceOf(found []Finding) map[string]time.Time {
	out := map[string]time.Time{}
	for _, f := range found {
		out[f.Reason] = f.Since
	}
	return out
}
