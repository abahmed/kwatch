package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A stated cause says when it began, so the incident layer can tell a
// revised cause from one that began long after people were told.
func TestExplainCauseReportsWhenItBegan(t *testing.T) {
	f := newFixture(t)
	node, pods := nodeWithPods(f, 2, "api")
	f.fail(node, "NotReady", failingH, 7, "")
	for _, pod := range pods {
		f.fail(pod, "NotReady", failingH, 8, "")
	}

	c := requireCause(t, f.explain(), pods[0], node.String())

	if !c.Began.Equal(t0.Add(7 * time.Minute)) {
		t.Fatalf("began = %v, want the node failure at +7m", c.Began)
	}
}

// A zone or pool went wrong when its first node broke.
func TestGroupStartIsItsFirstBrokenNode(t *testing.T) {
	f := newFixture(t)
	nodes := f.nodes("zone-a", "n1", "n2", "n3")
	f.fail(nodes[0], "NotReady", failingH, 7, "")
	f.fail(nodes[1], "NotReady", failingH, 4, "")
	f.fail(nodes[2], "PressureStall", degradedH, 1, "")
	v := newView(f.snapshot())

	start := v.startOf(inventory.CoreID(kube.KindZone, "", "zone-a"))

	if !start.ok || !start.t.Equal(t0.Add(4*time.Minute)) {
		t.Fatalf("zone start = %+v, want the first failing node at +4m",
			start)
	}
}

// A long-standing degraded finding does not date the failure: a pod
// throttled for days still fails anew when its node breaks.
func TestExplainOldDegradedFindingDoesNotBlockNewCause(t *testing.T) {
	f := newFixture(t)
	node, pods := nodeWithPods(f, 1, "api")
	f.fail(pods[0], "CPUThrottled", degradedH, -3000, "")
	f.fail(node, "NotReady", failingH, 60, "")
	f.fail(pods[0], "NotReady", failingH, 61, "")

	requireCause(t, f.explain(), pods[0], node.String())
}

// The trace lists, per failure, the upstream entities that were reached
// and showed nothing wrong, so a message can say what was checked.
func TestExplainTraceListsCheckedUpstreamEntities(t *testing.T) {
	f := newFixture(t)
	node, pods := nodeWithPods(f, 1, "api")
	f.fail(pods[0], detection.ModeCrashLoop, failingH, 2, "")

	e := f.explain()

	if len(e.Areas) != 1 {
		t.Fatalf("areas = %d, want 1", len(e.Areas))
	}
	checked := e.Areas[0].Trace.Checked[pods[0]]
	found := false
	for _, id := range checked {
		found = found || id == node
	}
	if !found {
		t.Fatalf("the healthy node must be listed as checked: %v", checked)
	}
}

// A Service whose empty endpoints only repeat its failing pods is not
// what its caller's failure is blamed on, but it is not healthy either:
// it is never listed as checked.
func TestExplainTraceLeavesOutAFailingService(t *testing.T) {
	f := newFixture(t)
	svc, api, cache := redisFixture(f, 1, 0)
	f.apply(inventory.Observation{Kind: inventory.Observed,
		Entity: cache[0], Attributes: map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(false)}})
	f.fail(svc, detection.ModeNoEndpoints, failingH, 2, "")
	f.fail(cache[0], detection.ModeNotReady, failingH, 1, "")
	failAPI(f, api, refusedRedis)

	for _, area := range f.explain().Areas {
		for effect, checked := range area.Trace.Checked {
			for _, id := range checked {
				if id == svc {
					t.Fatalf("%s lists %s as checked", effect, svc)
				}
			}
		}
	}
}

// A Service with no ready endpoint that has no finding yet (its detector
// is still waiting) is not "checked and fine" for the init container
// waiting on it; one with ready endpoints still is.
func TestExplainTraceLeavesOutAServiceWithNoReadyEndpoints(t *testing.T) {
	for ready, want := range map[int]bool{0: false, 1: true} {
		f := newFixture(t)
		svc, api, _ := redisFixture(f, 0, ready)
		init := waitingInit(f, api[0])

		got := false
		for _, area := range f.explain().Areas {
			for _, id := range area.Trace.Checked[init] {
				got = got || id == svc
			}
		}
		if got != want {
			t.Fatalf("ready=%d: service checked = %v, want %v", ready,
				got, want)
		}
	}
}
