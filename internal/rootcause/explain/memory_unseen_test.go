package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// downUnderPressure is node n1 not ready since notReady while it last
// reported memory pressure, with pods of two workloads failing on it
// and their other replicas healthy on n2. It returns a failing pod.
func downUnderPressure(
	f *fixture, notReady time.Time,
) (node, pod inventory.EntityID) {
	nodes := f.nodes("zone-a", "n1", "n2")
	ready := kube.ConditionKey("Ready")
	f.setAttrs(nodes[0], attrs{
		kube.ConditionKey("MemoryPressure"): inventory.Text("True"),
		ready:                               inventory.Text("Unknown"),
		ready + kube.AttrConditionSince:     inventory.Time(notReady)})
	f.fail(nodes[0], detection.ModeNotReady, failingH, 1, "")
	a := f.workload("shop", "api", 2, nodes...)
	b := f.workload("shop", "service-a", 2, nodes...)
	f.fail(a[0], detection.ModeNotReady, failingH, 2, "")
	f.fail(b[0], detection.ModeNotReady, failingH, 2, "")
	return nodes[0], a[0]
}

// A node that ran out of memory before kwatch began watching is not the
// stated cause of the pods on it: what used the memory up is out of
// sight (a workload gone, the kernel's events expired).
func TestNodeOutOfMemoryBeforeTheStartIsNoCause(t *testing.T) {
	f := newFixture(t)
	node, pod := downUnderPressure(f, t0)
	s := f.snapshot()
	s.Started = t0.Add(time.Hour)

	if c, ok := Explain(s).CauseOf(pod); ok && c.Root == node {
		t.Fatalf("cause of %s = %s (%s), want no node: it ran out of "+
			"memory before kwatch watched", pod, c.Root, c.Row)
	}
}

// The same node seen failing while kwatch watched stays the cause.
func TestNodeOutOfMemorySeenLiveStaysTheCause(t *testing.T) {
	f := newFixture(t)
	node, pod := downUnderPressure(f, t0.Add(time.Minute))
	s := f.snapshot()
	s.Started = t0

	requireCause(t, Explain(s), pod, node.String())
}

// A node down before the start without memory pressure is judged as
// usual: nothing says something used its memory up.
func TestNodeDownBeforeTheStartWithoutPressureStays(t *testing.T) {
	f := newFixture(t)
	node, pod := downUnderPressure(f, t0)
	f.setAttrs(node, attrs{
		kube.ConditionKey("MemoryPressure"): inventory.Text("False")})
	s := f.snapshot()
	s.Started = t0.Add(time.Hour)

	requireCause(t, Explain(s), pod, node.String())
}
