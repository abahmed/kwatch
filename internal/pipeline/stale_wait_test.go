package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// nodeFaulty raises a finding on every node it judges.
type nodeFaulty struct{}

func (nodeFaulty) Name() string { return "node-faulty" }

func (nodeFaulty) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindNode}
}

func (nodeFaulty) Detect(
	detection.Context, inventory.Entity,
) []detection.Finding {
	return []detection.Finding{{Reason: reasons.NodeNotReady,
		Severity: detection.Critical, Summary: "not ready"}}
}

// A node judged while its watch was stale is held, and the list that
// ends the gap does not bring it again when it did not change. It is
// judged as soon as the watch gets through, not at its next recheck a
// minute later: the pods listed with it are explained with it.
func TestHeldEntityIsJudgedOnceTheWatchGetsThrough(t *testing.T) {
	fresh := false
	var resynced []time.Time
	start := time.Date(2026, 9, 29, 14, 0, 0, 0, time.UTC)
	h := newHarnessWith(t, start, func(d *Dependencies) {
		d.Detectors = detection.NewRegistry(nil, nodeFaulty{})
		d.Detectors.SetFresh(func(inventory.Kind) bool { return fresh })
		d.Resynced = func() []time.Time { return resynced }
	})
	h.add(kube.NodeSchema{}, node("n1", time.Time{}))
	n1 := inventory.CoreID(kube.KindNode, "", "n1")
	h.run(start, time.Second)
	require.Empty(t, h.engine.tracker.Active(n1), "held while stale")

	h.now = start.Add(20 * time.Second)
	fresh, resynced = true, []time.Time{h.now}
	h.run(h.now, time.Second)

	assert.NotEmpty(t, h.engine.tracker.Active(n1),
		"judged when the watch got through")
}

func TestStaleHoldsReleaseOncePerResync(t *testing.T) {
	var h staleHolds
	n1 := inventory.EntityID{Kind: "node", Name: "n1"}
	at := time.Date(2026, 9, 29, 14, 0, 0, 0, time.UTC)
	h.record(n1, true)
	if got := h.ready(func() []time.Time { return nil }); len(got) != 0 {
		t.Fatalf("released %v before a resync", got)
	}
	resynced := func() []time.Time { return []time.Time{at} }
	if got := h.ready(resynced); len(got) != 1 || got[0] != n1 {
		t.Fatalf("released %v, want the held node", got)
	}
	h.record(n1, true)
	if got := h.ready(resynced); len(got) != 0 {
		t.Fatalf("released %v again for the same resync", got)
	}
}

func TestStaleHoldsForgetAnEntityJudgedFresh(t *testing.T) {
	var h staleHolds
	n1 := inventory.EntityID{Kind: "node", Name: "n1"}
	h.record(n1, true)
	h.record(n1, false)
	at := time.Date(2026, 9, 29, 14, 0, 0, 0, time.UTC)
	resynced := func() []time.Time { return []time.Time{at} }
	if got := h.ready(resynced); len(got) != 0 {
		t.Fatalf("released %v, want none", got)
	}
}
