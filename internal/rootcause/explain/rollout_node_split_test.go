package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// allocationFixture rolls shop/api out to a new ReplicaSet with three
// pods, one on each of n1, n2 and n3. n1 is short of memory when
// pressured; the pod on n1 keeps crashing with text, the others run.
func allocationFixture(
	t *testing.T, pressured bool, text string,
) (*fixture, inventory.EntityID) {
	f := newFixture(t)
	nodes := f.nodes("zone-a", "n1", "n2", "n3")
	pods := f.workload("shop", "api", 3, nodes...)
	dep := inventory.CoreID(kube.KindDeployment, "shop", "api")
	old := inventory.CoreID(kube.KindReplicaSet, "shop", "api-0")
	f.add(old, inventory.CoreID(kube.KindPod, "shop", "api-0-0"))
	f.relate(old, inventory.OwnedBy, dep)
	f.relate(inventory.CoreID(kube.KindPod, "shop", "api-0-0"),
		inventory.OwnedBy, old)
	f.change(dep, 1, "containers[app].image")
	if pressured {
		f.fail(nodes[0], detection.ModeMemoryPressure, failingH, 1, "")
	}
	f.fail(containerOf(pods[0]), detection.ModeCrashLoop, failingH, 2, text)
	return f, containerOf(pods[0])
}

// A crash that quotes a failed allocation on a node short of memory is
// the node's, while the same revision runs on the other nodes: the
// release is ruled out. The twins: an unpressured node leaves it to
// the release, and a crash that quotes no allocation is not the node's.
func TestNodeMemoryPressureExplainsAnAllocationFailure(t *testing.T) {
	alloc := "fatal: cannot allocate memory"
	f, effect := allocationFixture(t, true, alloc)
	c := requireCause(t, f.explain(), effect, "node//n1")
	if c.Row != RuleNodeMemoryPressure {
		t.Fatalf("row = %s, want %s", c.Row, RuleNodeMemoryPressure)
	}

	f, effect = allocationFixture(t, false, alloc)
	requireCause(t, f.explain(), effect, "deployment/shop/api")

	f, effect = allocationFixture(t, true, "panic: nil map")
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Row == RuleNodeMemoryPressure {
		t.Fatalf("a crash without an allocation failure is the node's")
	}
}

// The rollout is vetoed only when its failing pod's node fails and the
// same revision runs elsewhere.
func TestRevisionRunsElsewhereVetoesTheRollout(t *testing.T) {
	dep := inventory.CoreID(kube.KindDeployment, "shop", "api")
	for _, pressured := range []bool{false, true} {
		f, _ := allocationFixture(t, pressured, "panic: nil map")

		got := scoreOf(t, f, dep, scoreRevision)

		if vetoed := got.veto != ""; vetoed != pressured {
			t.Errorf("node failing %v: veto %q", pressured, got.veto)
		}
	}
}

// A rollout that left a failing pod of an earlier revision is penalised
// even while an older revision stays healthy.
func TestScoreRevisionPenalisesAFailingPreviousRevision(t *testing.T) {
	for _, oldFails := range []bool{false, true} {
		f, c := releaseFixture(t, oldFails)
		dep := c.Root
		oldest := inventory.CoreID(kube.KindReplicaSet, "shop", "service-a-0")
		pod := inventory.CoreID(kube.KindPod, "shop", "service-a-0-x")
		f.add(oldest, pod)
		f.relate(oldest, inventory.OwnedBy, dep)
		f.relate(pod, inventory.OwnedBy, oldest)

		got := scoreOf(t, f, dep, scoreRevision)

		if penalised := got.weight < 0; penalised != oldFails {
			t.Errorf("previous fails %v: outcome %+v", oldFails, got)
		}
	}
}
