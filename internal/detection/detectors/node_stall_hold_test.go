package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// stallRead sets the node's CPU stall at minute and counts the findings.
func stallRead(
	r *detection.Registry, m *inventory.Model, node inventory.EntityID,
	minute int, stall float64,
) int {
	at := t0.Add(time.Duration(minute) * time.Minute)
	put(m, node, at, map[string]inventory.Value{
		kube.AttrCPUPSI: inventory.Number(stall)})
	return len(r.Evaluate(m, at, node).Findings)
}

// A reported stall whose reading dips for a few minutes between bursts
// stays one finding; it ends once the reading has stayed low.
func TestNodeStallSurvivesShortDips(t *testing.T) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	r := detection.NewRegistry(nil, NodeUsage{})
	stallRead(r, m, node, 0, 25)
	assert.Equal(t, 1, stallRead(r, m, node, 5, 25))

	for minute, stall := range []float64{8, 8, 8, 24, 6, 6, 6, 6, 6} {
		assert.Equal(t, 1, stallRead(r, m, node, 6+minute, stall),
			"minute %d", 6+minute)
	}
	assert.Equal(t, 1, stallRead(r, m, node, 19, 6))
	assert.Equal(t, 0, stallRead(r, m, node, 20, 6))
	// A new stall waits psiSustain again.
	assert.Equal(t, 0, stallRead(r, m, node, 21, 25))
}

// The hold is for a reported stall only: a dip before psiSustain still
// restarts the wait.
func TestNodeStallNotYetReportedHasNoHold(t *testing.T) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	r := detection.NewRegistry(nil, NodeUsage{})
	stallRead(r, m, node, 0, 25)

	assert.Equal(t, 0, stallRead(r, m, node, 2, 8))
	assert.Equal(t, 0, stallRead(r, m, node, 5, 25))
}

// A stall kept through its hold says when its reading went low, so the
// incident counts the failure until then, not until the hold ended. A
// burst during the hold clears that moment again.
func TestNodeStallKeptSaysWhenItCleared(t *testing.T) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	r := detection.NewRegistry(nil, NodeUsage{})
	clearing := func(minute int, stall float64) time.Time {
		at := t0.Add(time.Duration(minute) * time.Minute)
		put(m, node, at, map[string]inventory.Value{
			kube.AttrCPUPSI: inventory.Number(stall)})
		found := r.Evaluate(m, at, node).Findings
		if !assert.Len(t, found, 1, "minute %d", minute) {
			return time.Time{}
		}
		return found[0].Clearing
	}
	stallRead(r, m, node, 0, 25)
	assert.True(t, clearing(5, 25).IsZero(), "still stalled")
	assert.Equal(t, t0.Add(6*time.Minute), clearing(6, 8))
	assert.Equal(t, t0.Add(6*time.Minute), clearing(7, 8))
	assert.True(t, clearing(8, 24).IsZero(), "stalled again")
	assert.Equal(t, t0.Add(9*time.Minute), clearing(9, 6))
}
