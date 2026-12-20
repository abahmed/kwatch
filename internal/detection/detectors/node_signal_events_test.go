package detectors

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

// signalNote records a Warning event of a source about the node.
func signalNote(
	m *inventory.Model, node inventory.EntityID, at time.Time,
	source, reason, message string,
) {
	m.Apply(inventory.Observation{
		Kind: inventory.Noted, Source: source, At: at, Entity: node,
		Note: inventory.Note{At: at, Source: source, Reason: reason,
			Message: message, Count: 1, Warning: true},
	})
}

func evalSignals(
	m *inventory.Model, node inventory.EntityID,
) []detection.Finding {
	r := detection.NewRegistry(nil, NewNode(0))
	return r.Evaluate(m, t0.Add(time.Minute), node).Findings
}

// A problem node-problem-detector logs without a condition is a finding
// that names the event and says where it came from.
func TestNodeProblemDetectorEventIsAFinding(t *testing.T) {
	m, node := conditionedNode(map[string]string{"Ready": "True"})
	signalNote(m, node, t0, "kernel-monitor", "TaskHung",
		"task docker:7421 blocked for more than 120 seconds.")

	got := evalSignals(m, node)

	require.Len(t, got, 1)
	assert.Equal(t, reasons.NodeConditionPrefix+"TaskHung", got[0].Reason)
	assert.Equal(t, detection.NodeConditionModeOf("TaskHung"), got[0].Mode)
	assert.Contains(t, got[0].Summary, "Reports TaskHung")
	assert.Contains(t, got[0].Summary, "node problem detector")
	assert.False(t, got[0].Advisory)
}

// The same problem in a True condition is already reported there.
func TestNodeProblemEventYieldsToItsCondition(t *testing.T) {
	m, node := conditionedNode(map[string]string{
		"Ready": "True", "KernelDeadlock": "True"})
	signalNote(m, node, t0, "kernel-monitor", "TaskHung", "hung")

	got := evalSignals(m, node)

	for _, f := range got {
		assert.NotEqual(t, reasons.NodeConditionPrefix+"TaskHung", f.Reason)
	}
}

// A clock warning is only quoted beside a failure; an event nobody
// knows is not a node problem.
func TestNodeClockEventIsAdvisoryAndUnknownEventIsIgnored(t *testing.T) {
	m, node := conditionedNode(map[string]string{"Ready": "True"})
	signalNote(m, node, t0, "ntp-custom-plugin-monitor", "NTPIsDown", "x")
	signalNote(m, node, t0, "kubelet", "SomethingOdd", "x")
	signalNote(m, node, t0, "kernel-monitor", "NTPIsDown", "x")

	got := evalSignals(m, node)

	require.Len(t, got, 1)
	assert.True(t, got[0].Advisory)
}

// A system OOM no container kill explains blames the node and names the
// victim; one a container's OOM kill sits beside leaves the verdict to
// that container.
func TestSystemOOMIsReportedUnlessAContainerKillExplainsIt(t *testing.T) {
	m, node := conditionedNode(map[string]string{"Ready": "True"})
	signalNote(m, node, t0, "kubelet", "SystemOOM",
		"System OOM encountered, victim process: orders, pid: 4242")

	got := evalSignals(m, node)

	require.Len(t, got, 1)
	assert.Contains(t, got[0].Summary, "the kernel killed orders")

	pod := inventory.EntityID{Kind: kube.KindPod, Namespace: "shop",
		Name: "orders-0"}
	container := kube.ContainerID("shop", "orders-0", "app")
	put(m, pod, t0, nil)
	put(m, container, t0, map[string]inventory.Value{
		kube.AttrLastReason:   inventory.Text(reasons.OOMKilled),
		kube.AttrLastFinished: inventory.Time(t0.Add(30 * time.Second)),
	})
	link(m, pod, inventory.RunsOn, node)
	link(m, container, inventory.PartOf, pod)

	assert.Empty(t, evalSignals(m, node))
}

// A node already reporting memory pressure says it there; its system OOM
// adds no second problem.
func TestSystemOOMOnAPressuredNodeAddsNothing(t *testing.T) {
	m, node := conditionedNode(map[string]string{
		"Ready": "True", "MemoryPressure": "True"})
	signalNote(m, node, t0, "kubelet", "SystemOOM",
		"System OOM encountered, victim process: ingest, pid: 4121")

	for _, f := range evalSignals(m, node) {
		assert.NotEqual(t, reasons.NodeConditionPrefix+"SystemOOM", f.Reason)
	}
}
