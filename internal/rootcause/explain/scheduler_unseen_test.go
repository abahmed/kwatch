package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// shortOfCPU is a pod of shop/api created at born and waiting for a
// node that has the cpu it asks for.
func shortOfCPU(f *fixture, born time.Time) inventory.EntityID {
	pod := f.workload("shop", "api", 1)[0]
	f.attrs(pod, map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(born)})
	f.findings[pod] = append(f.findings[pod], detection.Finding{
		Entity: pod, Reason: "Unschedulable", Mode: detection.ModePending,
		Health: failingH, Since: t0.Add(2 * time.Minute),
		Summary: "Pod cannot be scheduled",
		Evidence: []detection.Evidence{{Label: "scheduler",
			Value: "0/3 nodes are available: 3 Insufficient cpu."}},
	})
	return pod
}

// A pod that was already waiting when kwatch began watching is not
// blamed on the shortage: what took the room (a node removed, drained
// or preempted for before the start) is out of sight.
func TestCapacityOfAWaitBeforeTheStartIsNoCause(t *testing.T) {
	f := newFixture(t)
	pod := shortOfCPU(f, t0)
	s := f.snapshot()
	s.Started = t0.Add(30 * time.Second)

	c, ok := Explain(s).CauseOf(pod)
	if ok && c.Row != RuleSelf {
		t.Fatalf("cause of %s = %s (%s), want none: the wait began "+
			"before kwatch watched", pod, c.Root, c.Row)
	}
}

// A pod that began to wait while kwatch watched keeps the scheduler's
// capacity reason.
func TestCapacityOfAWaitSeenLiveStaysTheCause(t *testing.T) {
	f := newFixture(t)
	pod := shortOfCPU(f, t0.Add(time.Minute))
	s := f.snapshot()
	s.Started = t0

	c := requireCause(t, Explain(s), pod, "scheduling//Insufficient cpu")
	if c.Row != "scheduler-capacity" {
		t.Fatalf("row = %s, want scheduler-capacity", c.Row)
	}
}

// Another scheduling reason names the constraint itself, whenever the
// wait began.
func TestSelectorReasonOfAWaitBeforeTheStartStays(t *testing.T) {
	f := newFixture(t)
	pod := f.workload("shop", "api", 1)[0]
	f.attrs(pod, map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(t0)})
	pendingWith(f, pod, "0/3 nodes are available: 3 node(s) didn't "+
		"match Pod's node affinity/selector.")
	s := f.snapshot()
	s.Started = t0.Add(time.Hour)

	if _, ok := Explain(s).CauseOf(pod); !ok {
		t.Fatal("a selector no node meets lost its cause")
	}
}

// A node removed after kwatch began watching is not why a pod waits
// that was waiting already: the pod waited before the node went. The
// same removal still explains a pod that began to wait after it.
func TestRemovalAfterTheStartIsNotWhyAnEarlierWaitWaits(t *testing.T) {
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", "etl-1")
	for _, tc := range []struct {
		name string
		born time.Time
		want int
	}{
		{"waiting before the start", t0.Add(-time.Minute), 0},
		{"waiting since after the start", t0.Add(time.Minute), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			twoRemovals(f)
			pod := unplaced(f, rs, "etl-new", "Insufficient cpu")
			f.attrs(pod, map[string]inventory.Value{
				kube.AttrCreated: inventory.Time(tc.born)})
			s := f.snapshot()
			s.Started = t0
			got := newView(s).removedNodeHops(pod)
			if len(got) != tc.want {
				t.Fatalf("hops = %v, want %d", got, tc.want)
			}
		})
	}
}

// Nor is the waiting pod the cause of what fails downstream of it, a
// Service left without a ready backend, and its workload is not blamed
// for lack of a cause: the wait is why, and what made it is unknown.
func TestWaitBeforeTheStartIsNoCauseDownstream(t *testing.T) {
	f := newFixture(t)
	pod := shortOfCPU(f, t0)
	svc := inventory.CoreID(kube.KindService, "shop", "api")
	f.add(svc)
	f.links[svc] = []Link{{Type: inventory.Selects, To: pod}}
	f.fail(svc, "NoEndpoints", failingH, 3, "")
	s := f.snapshot()
	s.Started = t0.Add(30 * time.Second)

	e := Explain(s)
	owner := deployment("shop", "api")
	for _, effect := range []inventory.EntityID{pod, svc} {
		if c, ok := e.CauseOf(effect); ok &&
			(c.Root == pod || c.Root == owner) {
			t.Fatalf("cause of %s = %s (%s), want neither the waiting "+
				"pod nor its workload", effect, c.Root, c.Row)
		}
	}
}

// A rollout's new pod asks for room its own template sets: the
// shortage is its cause, even when the wait began before kwatch
// watched.
func TestCapacityOfARolloutPodBeforeTheStartStays(t *testing.T) {
	f := newFixture(t)
	pod := shortOfCPU(f, t0)
	owner := deployment("shop", "api")
	old := inventory.CoreID(kube.KindReplicaSet, "shop", "api-0")
	f.add(old)
	f.relate(old, inventory.OwnedBy, owner)
	f.revision(old, "1")
	f.revision(inventory.CoreID(kube.KindReplicaSet, "shop", "api-1"), "2")
	s := f.snapshot()
	s.Started = t0.Add(30 * time.Second)

	requireCause(t, Explain(s), pod, "scheduling//Insufficient cpu")
}
