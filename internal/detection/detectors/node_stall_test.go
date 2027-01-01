package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// stallAfterSustain is the node findings once a stall has lasted.
func stallAfterSustain(
	m *inventory.Model, node inventory.EntityID,
) []detection.Finding {
	registry := detection.NewRegistry(nil, NodeUsage{})
	registry.Evaluate(m, t0, node)
	return registry.Evaluate(m, t0.Add(psiSustain), node).Findings
}

// The finding says what it stands on: the level and how long it held
// in the summary, the share of the last minute and the resource in the
// evidence.
func TestNodeStallCarriesItsReading(t *testing.T) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	put(m, node, t0, map[string]inventory.Value{
		kube.AttrCPUPSI: inventory.Number(27.6)})

	got := stallAfterSustain(m, node)

	require.Len(t, got, 1)
	assert.Equal(t, "Node is under CPU pressure: tasks waited for CPU "+
		"over 20% of the time for 5 minutes", got[0].Summary)
	assert.Equal(t, []detection.Evidence{
		{Label: detection.EvidenceStalled, Value: "27% of the last minute"},
		{Label: detection.EvidenceStalledOn, Value: "CPU"},
	}, got[0].Evidence)
}

// Without a pressure reading there is no stall to report.
func TestNodeStallNeedsAReading(t *testing.T) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	put(m, node, t0, map[string]inventory.Value{
		kube.AttrCPUAllocatable: inventory.Number(2000)})

	assert.Empty(t, stallAfterSustain(m, node))
}

// throttledNode is a 2-CPU node at a fifth of its CPU whose tasks
// stall on CPU 22% of the time, with one container under its limit
// that the kernel throttles in throttled percent of its periods.
func throttledNode(throttled float64) (*inventory.Model, inventory.EntityID) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	put(m, node, t0, map[string]inventory.Value{
		kube.AttrCPUPSI:         inventory.Number(22),
		kube.AttrCPUAllocatable: inventory.Number(2000),
	})
	c := addCPUContainer(m, node, "monitor", 80, 500)
	put(m, c, t0, map[string]inventory.Value{
		kube.AttrCPUUsageMilli: inventory.Number(80),
		kube.AttrThrottledPct:  inventory.Number(throttled)})
	addCPUContainer(m, node, "service-a", 300, 0)
	return m, node
}

// A container throttled in a quarter of its periods on a node with
// CPU to spare is what stalls: the node is not short of CPU. Below
// the threshold share the stall stays the node's.
func TestCPUStallFromThrottledContainerIsNotNodePressure(t *testing.T) {
	m, node := throttledNode(26)
	assert.Empty(t, stallAfterSustain(m, node))

	m, node = throttledNode(5)
	got := stallAfterSustain(m, node)
	require.Len(t, got, 1)
	assert.Equal(t, reasons.NodePSIHigh, got[0].Reason)
}
