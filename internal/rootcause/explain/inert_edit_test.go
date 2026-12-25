package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A node that broke minutes after the pods did not break them. Relabeling,
// tainting or cordoning it just before must not change that verdict.
func TestInertNodeEditDoesNotMakeALateNodeTheCause(t *testing.T) {
	for _, mode := range []detection.Mode{
		"NotReady", "MemoryPressure", "DiskPressure",
	} {
		want := lateNodeCause(t, mode, "")
		for _, path := range []string{
			"labels.team", "spec.taints", "spec.unschedulable",
		} {
			got := lateNodeCause(t, mode, path)
			if got.Root != want.Root || got.Confidence != want.Confidence ||
				!got.Began.Equal(want.Began) {
				t.Errorf("%s after a %s edit: %s %.2f began %v, "+
					"want %s %.2f began %v", mode, path, got.Root,
					got.Confidence, got.Began, want.Root,
					want.Confidence, want.Began)
			}
		}
	}
}

func lateNodeCause(
	t *testing.T, mode detection.Mode, path string,
) Cause {
	t.Helper()
	f := newFixture(t)
	node := f.nodes("zone-a", "n1", "n2")[0]
	pods := f.workload("shop", "api", 3, node)
	for _, pod := range pods {
		f.fail(pod, detection.ModeEvicted, failingH, 2, "")
	}
	f.fail(node, mode, failingH, 8, "")
	if path != "" {
		f.change(node, 1, path)
	}
	c, ok := f.explain().CauseOf(pods[0])
	if !ok {
		t.Fatalf("%s: no cause", mode)
	}
	return c
}

// An upgraded kubelet can break its node: the edit is evidence, but it
// does not say that the node's own failure came first.
func TestEditBeforeALateFailureIsNotAnEarlyFailure(t *testing.T) {
	f := newFixture(t)
	node, pods := nodeWithPods(f, 2, "api")
	f.change(node, 1, "status.nodeInfo.kubeletVersion")
	f.fail(node, "NotReady", failingH, 8, "")
	for _, pod := range pods {
		f.fail(pod, "NotReady", failingH, 2, "")
	}
	requireWeight(t, scoreOf(t, f, node, scoreTemporal), 0)
	requireWeight(t, scoreOf(t, f, node, scoreChange), ChangeWeight)
}

// The edit of a node that does not fail stays a change.
func TestLabelEditOfAHealthyNodeStillCounts(t *testing.T) {
	f := newFixture(t)
	node := f.nodes("zone-a", "n1")[0]
	change := inventory.Change{Entity: node, At: t0,
		Fields: []inventory.FieldChange{{Path: "labels.disk"}}}
	v := newView(f.snapshot())
	if node.Kind != kube.KindNode || v.inertEdit(change) {
		t.Error("the lost label may be what the pods select")
	}
}

// Relabeling a failing pod is no cause of its failure; relabeling a
// healthy one can take it out of a Service.
func TestLabelEditOfAFailingPodIsInert(t *testing.T) {
	f := newFixture(t)
	node := f.nodes("zone-a", "n1")[0]
	pods := f.workload("shop", "db", 2, node)
	pod := pods[0]
	f.failError(containerOf(pod), detection.ModeCrashLoop, "corrupted")
	v := newView(f.snapshot())
	if v.inertEdit(inventory.Change{Entity: pods[1], At: t0,
		Fields: []inventory.FieldChange{{Path: "metadata.labels"}}}) {
		t.Error("a label edit of a healthy pod is inert")
	}
	for path, want := range map[string]bool{
		"metadata.labels": true, "spec.containers": false,
	} {
		change := inventory.Change{Entity: pod, At: t0,
			Fields: []inventory.FieldChange{{Path: path}}}
		if got := v.inertEdit(change); got != want {
			t.Errorf("edit of %s inert = %v, want %v", path, got, want)
		}
	}
}

// A node owns its static pods. Relabeling it does not roll them out.
func TestNodeEditIsNoRolloutOfItsStaticPods(t *testing.T) {
	f := newFixture(t)
	node := f.nodes("zone-a", "n1")[0]
	pod := inventory.CoreID(kube.KindPod, "kube-system", "kube-apiserver-n1")
	v := newView(f.snapshot())
	edit := inventory.Change{Entity: node, At: t0,
		Fields: []inventory.FieldChange{{Path: "labels.team"}}}
	if !v.notRollout(node, pod, edit) {
		t.Error("the node's label edit reads as a rollout")
	}
}
