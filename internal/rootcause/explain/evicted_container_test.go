package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
)

// A container that exited with code 137 because the kubelet evicted its
// pod is explained by the node that evicted it, like the pod.
func TestEvictedPodsContainerExitFollowsTheNode(t *testing.T) {
	f := newFixture(t)
	nodes := f.nodes("zone-a", "n1")
	f.fail(nodes[0], detection.ModeDiskPressure, failingH, 1, "")
	effect := nodes[0]
	for _, name := range []string{"orders", "service-b"} {
		pod := f.workload("shop", name, 1, nodes[0])[0]
		f.fail(pod, detection.ModeEvicted, failingH, 2, "ephemeral-storage")
		f.fail(containerOf(pod), "Error", failingH, 2, "exited with 137")
		effect = containerOf(pod)
	}

	c := requireCause(t, f.explain(), effect, nodes[0].String())
	if c.Row != "node-disk-pressure" {
		t.Fatalf("row = %s, want node-disk-pressure", c.Row)
	}
}

// The exit of a container whose pod was evicted is not a failure of
// its template: neither the release nor the failing owner explains it.
// The twin without the eviction is the release's.
func TestEvictedPodsExitIsNotTheRollouts(t *testing.T) {
	for _, evicted := range []bool{false, true} {
		f, dep, pod := startFixture(t, startSetup{oldReady: true})
		f.fail(containerOf(pod), detection.ModeError, failingH, 6,
			"exited with 137")
		f.fail(dep, detection.ModeReplicaFailure, failingH, 6, "")
		if evicted {
			f.fail(pod, detection.ModeEvicted, degradedH, 6, "memory")
		}

		row := rolloutRowOf(f, dep, containerOf(pod))

		if want := !evicted; (row != "") != want {
			t.Errorf("evicted %v: row %q", evicted, row)
		}
	}
}

// An evicted pod of an earlier revision is not the previous version
// failing on its own: its container exits because it was evicted.
func TestPodFailingLeavesOutAnEvictedPod(t *testing.T) {
	for _, evicted := range []bool{false, true} {
		f := newFixture(t)
		pod := f.workload("shop", "api", 1)[0]
		f.fail(containerOf(pod), detection.ModeError, failingH, 2, "")
		if evicted {
			f.fail(pod, detection.ModeEvicted, degradedH, 2, "memory")
		}

		if got := f.snapshot().podFailing(pod); got == evicted {
			t.Errorf("evicted %v: failing %v", evicted, got)
		}
	}
}
