package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// stallReadings sets the node's readings at minute and returns the
// evaluation.
func stallReadings(
	r *detection.Registry, m *inventory.Model, node inventory.EntityID,
	minute int, attrs map[string]inventory.Value,
) detection.Evaluation {
	at := t0.Add(time.Duration(minute) * time.Minute)
	put(m, node, at, attrs)
	return r.Evaluate(m, at, node)
}

// A memory stall is reported, then memory calms and CPU stalls hard.
// The memory stall in its clearing hold must not hide the CPU stall:
// the CPU stall counts from when it began and is reported once it has
// lasted psiSustain, with no gap between the two.
func TestNodeStallHoldDoesNotMaskOtherResource(t *testing.T) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	r := detection.NewRegistry(nil, NodeUsage{})
	for minute := 0; minute <= 5; minute++ {
		stallReadings(r, m, node, minute, map[string]inventory.Value{
			kube.AttrMemoryPSI: inventory.Number(40),
			kube.AttrCPUPSI:    inventory.Number(1)})
	}
	for minute := 6; minute <= 22; minute++ {
		found := stallReadings(r, m, node, minute,
			map[string]inventory.Value{
				kube.AttrMemoryPSI: inventory.Number(2),
				kube.AttrCPUPSI:    inventory.Number(60)}).Findings
		require.Len(t, found, 1, "minute %d", minute)
		on := evidenceValue(found[0], detection.EvidenceStalledOn)
		if minute < 11 {
			assert.Equal(t, "memory", on, "minute %d", minute)
			continue
		}
		assert.Equal(t, "CPU", on, "minute %d", minute)
		assert.Equal(t, t0.Add(6*time.Minute), found[0].Since)
		assert.True(t, found[0].Clearing.IsZero(), "minute %d", minute)
	}
}

// A reported stall stays while the kubelet cannot be read and the
// poller cleared the readings, up to the hold's end, which asks for a
// look of its own.
func TestNodeStallHeldWhileKubeletBlind(t *testing.T) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	r := detection.NewRegistry(nil, NodeUsage{})
	for minute := 0; minute <= 5; minute++ {
		stallReadings(r, m, node, minute, map[string]inventory.Value{
			kube.AttrMemoryPSI:       inventory.Number(40),
			kube.AttrKubeletFailures: inventory.Number(0)})
	}
	blind := map[string]inventory.Value{
		kube.AttrKubeletFailures: inventory.Number(3)}
	held := stallReadings(r, m, node, 8, blind)
	require.Len(t, held.Findings, 1)
	assert.Equal(t, t0, held.Findings[0].Since)
	assert.Equal(t, "memory",
		evidenceValue(held.Findings[0], detection.EvidenceStalledOn))
	assert.Empty(t, evidenceValue(held.Findings[0],
		detection.EvidenceStalled), "no share without a reading")
	assert.Equal(t, usageHoldMax+time.Nanosecond, held.RecheckAfter)

	back := stallReadings(r, m, node, 9, map[string]inventory.Value{
		kube.AttrMemoryPSI: inventory.Number(40)})
	require.Len(t, back.Findings, 1, "the stall goes on")
	assert.Equal(t, t0, back.Findings[0].Since)

	stallReadings(r, m, node, 10, blind)
	assert.Len(t, stallReadings(r, m, node, 40, blind).Findings, 1)
	assert.Empty(t, stallReadings(r, m, node, 41, blind).Findings,
		"the hold ends")
}

// A stall never reported is not held: the readings went with the
// kubelet before it lasted psiSustain.
func TestNodeStallUnreportedNotHeld(t *testing.T) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	r := detection.NewRegistry(nil, NodeUsage{})
	stallReadings(r, m, node, 0, map[string]inventory.Value{
		kube.AttrMemoryPSI: inventory.Number(40)})
	assert.Empty(t, stallReadings(r, m, node, 3, map[string]inventory.Value{
		kube.AttrKubeletFailures: inventory.Number(3)}).Findings)
}
