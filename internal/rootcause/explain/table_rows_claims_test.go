package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

var claimRowCases = []rowCase{
	{row: "resource-claim-unallocated",
		want: "resourceclaim.resource.k8s.io/ml/gpu-claim",
		build: func(f *fixture) inventory.EntityID {
			pod := f.workload("ml", "trainer", 1)[0]
			f.fail(pod, detection.ModePending, degradedH, 2, "")
			claim := inventory.NewEntityID("resource.k8s.io",
				"resourceclaim", "ml", "gpu-claim")
			f.add(claim)
			f.relate(claim, inventory.OwnedBy, pod)
			f.fail(claim, detection.ModeDeviceUnallocated, failingH, 1, "")
			return pod
		}},
}

// A claim with no finding of its own is not blamed for a pending pod.
func TestClaimWithoutFindingIsNotBlamed(t *testing.T) {
	f := newFixture(t)
	pod := f.workload("ml", "trainer", 1)[0]
	f.fail(pod, detection.ModePending, degradedH, 2, "")
	claim := inventory.NewEntityID("resource.k8s.io", "resourceclaim",
		"ml", "gpu-claim")
	f.add(claim)
	f.relate(claim, inventory.OwnedBy, pod)

	if c, ok := f.explain().CauseOf(pod); ok && c.Root == claim {
		t.Fatalf("a claim that reports nothing was blamed: %+v", c)
	}
}

// claimWaitingPod builds a pending pod that owns a claim with no finding
// of its own; message is what the scheduler says about the pod.
func claimWaitingPod(
	f *fixture, message string,
) (pod, claim inventory.EntityID) {
	pod = f.workload("ml", "trainer", 1)[0]
	claim = inventory.NewEntityID("resource.k8s.io", "resourceclaim",
		"ml", "gpu-claim")
	f.add(claim)
	f.relate(claim, inventory.OwnedBy, pod)
	f.findings[pod] = append(f.findings[pod], detection.Finding{
		Entity: pod, Reason: "Unschedulable", Mode: detection.ModePending,
		Health: failingH, Since: t0.Add(2 * time.Minute),
		Summary: "Pod cannot be scheduled",
		Evidence: []detection.Evidence{{Label: "scheduler",
			Value: message}},
	})
	return pod, claim
}

// When the scheduler says the pod's device claims cannot be allocated,
// the claim is the cause from the start, before it reports anything.
func TestExplainClaimNamedBySchedulerIsTheCause(t *testing.T) {
	f := newFixture(t)
	pod, claim := claimWaitingPod(f,
		"0/1 nodes are available: 1 cannot allocate all claims.")

	c := requireCause(t, f.explain(), pod, claim.String())
	if c.Row != "resource-claim-unallocated" {
		t.Fatalf("row = %s, want resource-claim-unallocated", c.Row)
	}
}

// A pod that owns a claim but is rejected for another reason keeps the
// scheduler's constraint as its cause.
func TestExplainClaimNotNamedBySchedulerIsNotBlamed(t *testing.T) {
	f := newFixture(t)
	pod, claim := claimWaitingPod(f,
		"0/1 nodes are available: 1 Insufficient cpu.")

	if c, ok := f.explain().CauseOf(pod); ok && c.Root == claim {
		t.Fatalf("a claim the scheduler does not name was blamed: %+v", c)
	}
}
