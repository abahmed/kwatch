package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A pod whose container restarted became ready again after a later
// start: the gap from its own start to ready is not how long one start
// takes, so it does not make the deadline short. The same pod without
// a restart does.
func TestProgressDeadlineIgnoresAPodThatStartedAgain(t *testing.T) {
	for restarts, short := range map[float64]bool{0: true, 3: false} {
		f := newFixture(t)
		deploy := slowRollout(f, 600, 4*time.Minute)
		pod := inventory.CoreID(kube.KindPod, "shop", "api-1-0")
		// Started three days ago, ready again since yesterday.
		f.observe(pod, map[string]inventory.Value{
			kube.AttrReady:      inventory.Bool(true),
			kube.AttrStartTime:  inventory.Time(t0.Add(-72 * time.Hour)),
			kube.AttrReadySince: inventory.Time(t0.Add(-24 * time.Hour)),
		})
		f.observe(containerOf(pod), map[string]inventory.Value{
			kube.AttrRestarts: inventory.Number(restarts),
		})
		if got := newView(f.snapshot()).deadlineShort(deploy); got != short {
			t.Errorf("restarts %v: deadline short = %v, want %v",
				restarts, got, short)
		}
	}
}

// A release whose new pods crash by themselves is broken, not slow:
// the deadline is not blamed, even when an old pod's start was longer
// than it.
func TestProgressDeadlineIsNotBlamedWhileNewPodsCrash(t *testing.T) {
	f := newFixture(t)
	deploy := slowRollout(f, 60, 4*time.Minute)
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", "api-2")
	pod := inventory.CoreID(kube.KindPod, "shop", "api-2-0")
	f.add(rs, pod, containerOf(pod))
	f.relate(rs, inventory.OwnedBy, deploy)
	f.relate(pod, inventory.OwnedBy, rs)
	f.relate(containerOf(pod), inventory.PartOf, pod)
	f.observe(containerOf(pod), map[string]inventory.Value{
		kube.AttrRestarts: inventory.Number(4),
	})
	f.fail(containerOf(pod), detection.ModeCrashLoop, failingH, 2, "")

	for _, area := range f.explain().Areas {
		for _, c := range append(area.Causes, area.Alternatives...) {
			if c.Row == RuleStartupBudgetTooShort {
				t.Fatalf("a crashing release was called slow: %+v", c)
			}
		}
	}
}

// A probe budget that a release outgrew is that release's: the
// rollback stays offered. Only a progress deadline the release did not
// set leaves nothing of it to undo.
func TestProbeBudgetKeepsTheRollbackOfItsRelease(t *testing.T) {
	f := newFixture(t)
	dep := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	newRS := inventory.CoreID(kube.KindReplicaSet, "shop", "service-a-7")
	oldRS := inventory.CoreID(kube.KindReplicaSet, "shop", "service-a-5")
	pod := inventory.CoreID(kube.KindPod, "shop", "service-a-7-a")
	f.add(dep, pod)
	for rs, revision := range map[inventory.EntityID]string{
		newRS: "7", oldRS: "5",
	} {
		f.observe(rs, map[string]inventory.Value{
			kube.AttrRevision: inventory.Text(revision)})
		f.relate(rs, inventory.OwnedBy, dep)
	}
	f.relate(pod, inventory.OwnedBy, newRS)
	f.fail(dep, "ProgressDeadlineExceeded", failingH, 3, "")
	got := f.snapshot().Record(Cause{
		Row: RuleStartupBudgetTooShort, Root: dep,
		Covers: []inventory.EntityID{pod},
		Changes: []inventory.Change{{Entity: dep, At: t0,
			Fields: []inventory.FieldChange{{
				Path: "containers[app].image", After: "x"}}}},
	})
	if got.RollbackRevision != "5" {
		t.Fatalf("rollback revision = %q, want 5", got.RollbackRevision)
	}
}
