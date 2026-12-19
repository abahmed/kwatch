package explain

import (
	"fmt"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// windowCase is a two-replica workload that crashes on flagLine 10
// minutes after t0, reading a ConfigMap when readsConfig is set.
func windowCase(
	t *testing.T, readsConfig bool,
) (*fixture, inventory.EntityID) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 2)
	for _, pod := range pods {
		if readsConfig {
			ref := inventory.CoreID(kube.KindConfigMap, "shop", "api-config")
			f.add(ref)
			f.relate(pod, inventory.References, ref)
		}
		f.fail(containerOf(pod), "CrashLoop", failingH, 10, flagLine)
	}
	return f, containerOf(pods[0])
}

func stated(s Snapshot, id inventory.EntityID) bool {
	c, ok := Explain(s).CauseOf(id)
	return ok && c.Row == OwnLogRow
}

// A watch that got through again after the failure began may have
// hidden an edit of what the pods read: the line is not the cause.
func TestOwnLogWaitsForAResyncAfterTheFailureBegan(t *testing.T) {
	f, id := windowCase(t, true)
	s := f.snapshot()
	if !stated(s, id) {
		t.Fatal("no own-log cause without a resync")
	}
	s.Resynced = []time.Time{t0.Add(12 * time.Minute)}
	if stated(s, id) {
		t.Fatal("stated across a watch gap that ended after the onset")
	}
	s.Resynced = []time.Time{t0.Add(5 * time.Minute)}
	if !stated(s, id) {
		t.Fatal("a resync before the failure hides nothing")
	}
}

// Pods that existed before kwatch began, failing within the causal
// window of its start, have an unseen history of edits.
func TestOwnLogWaitsForALateStart(t *testing.T) {
	f, id := windowCase(t, true)
	for i := range 2 {
		f.apply(inventory.Observation{Kind: inventory.Observed,
			Entity: inventory.CoreID(kube.KindPod, id.Namespace,
				fmt.Sprintf("api-1-%d", i)),
			Attributes: map[string]inventory.Value{
				kube.AttrCreated: inventory.Time(t0)}})
	}
	s := f.snapshot()
	s.Started = t0.Add(5 * time.Minute)
	if stated(s, id) {
		t.Fatal("stated for pods older than the start, within the window")
	}
	s.Started = t0.Add(-10 * time.Minute)
	if !stated(s, id) {
		t.Fatal("a pod created after the start was held back")
	}
	s.Started = t0.Add(5 * time.Minute)
	s.Window = 2 * time.Minute
	if !stated(s, id) {
		t.Fatal("a failure long after the start was held back")
	}
}

// A workload that reads nothing and is managed by nothing has no
// unseen edit to miss: a resync alone does not hold the line back.
func TestOwnLogNeedsAnUpstreamObjectToWait(t *testing.T) {
	f, id := windowCase(t, false)
	s := f.snapshot()
	s.Resynced = []time.Time{t0.Add(12 * time.Minute)}
	if !stated(s, id) {
		t.Fatal("held back with nothing upstream to have been edited")
	}
}

// A failure with no start time cannot be placed against the window.
func TestOwnLogWaitsForAFailureWithoutAStart(t *testing.T) {
	f, id := windowCase(t, true)
	for _, findings := range f.findings {
		for i := range findings {
			findings[i].Since = time.Time{}
		}
	}
	if stated(f.snapshot(), id) {
		t.Fatal("stated for a failure with no start")
	}
}
