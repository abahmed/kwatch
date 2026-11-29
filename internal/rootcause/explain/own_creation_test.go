package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// newJob adds a Job created a minute after t0 with n pods that exit
// with code 1 and say nothing, and the Job past its backoff limit.
func newJob(
	f *fixture, n int,
) (inventory.EntityID, []inventory.EntityID) {
	job := inventory.CoreID(kube.KindJob, "batch", "migrate")
	f.add(job)
	f.change(job, 1)
	var effects []inventory.EntityID
	for i := range n {
		pod := inventory.CoreID(kube.KindPod, "batch",
			"migrate-"+string(rune('a'+i)))
		f.add(pod, containerOf(pod))
		f.relate(pod, inventory.OwnedBy, job)
		f.relate(containerOf(pod), inventory.PartOf, pod)
		f.change(pod, 1)
		f.fail(containerOf(pod), detection.ModeError, failingH, 2, "")
		f.fail(pod, "PodFailed", failingH, 2, "")
		effects = append(effects, containerOf(pod), pod)
	}
	f.fail(job, detection.ModeJobFailedBackoffLimit, failingH, 3, "")
	return job, append(effects, job)
}

// requireNoCreationCause fails when a stated cause rests on the
// creation of the failing object or its owners: as its matched mode,
// or as a contribution that raised it.
func requireNoCreationCause(t *testing.T, e Explanation) {
	t.Helper()
	for _, area := range e.Areas {
		for _, c := range area.Causes {
			if c.Mode == ModeCreated {
				t.Errorf("creation stated as the cause: %+v", c)
			}
			for _, got := range c.Contributions {
				if got.Code == rootcause.ProofCreated && got.Weight > 0 {
					t.Errorf("creation raised %v: %+v", c.Root, got)
				}
			}
		}
	}
}

// sameWithoutCreations requires the causes of effects to be what they
// are when nothing was created: a creation of the failing chain
// neither names a cause nor raises one's confidence.
func sameWithoutCreations(
	t *testing.T, f *fixture, effects []inventory.EntityID,
) {
	t.Helper()
	with := f.explain()
	requireNoCreationCause(t, with)
	for id, changes := range f.changes {
		var kept []inventory.Change
		for _, change := range changes {
			if !change.Created {
				kept = append(kept, change)
			}
		}
		f.changes[id] = kept
	}
	without := f.explain()
	for _, effect := range effects {
		a, okA := with.CauseOf(effect)
		b, okB := without.CauseOf(effect)
		if okA != okB || a.Root != b.Root || a.Row != b.Row ||
			a.Confidence != b.Confidence {
			t.Errorf("%v: created %v %+v, not created %v %+v", effect,
				okA, a, okB, b)
		}
	}
}

// A new Job whose pods fail at once is not explained by its own
// creation, nor by the creation of its pods.
func TestNewJobIsNotCausedByItsOwnCreation(t *testing.T) {
	f := newFixture(t)
	_, effects := newJob(f, 3)
	sameWithoutCreations(t, f, effects)
}

// A new Deployment that crash-loops is not blamed through its own
// creation either: no rollout row, and no "changed shortly before".
func TestNewDeploymentIsNotCausedByItsOwnCreation(t *testing.T) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 2)
	f.change(inventory.CoreID(kube.KindDeployment, "shop", "api"), 1)
	f.change(inventory.CoreID(kube.KindReplicaSet, "shop", "api-1"), 1)
	var effects []inventory.EntityID
	for _, pod := range pods {
		f.fail(containerOf(pod), detection.ModeCrashLoop, failingH, 2, "")
		effects = append(effects, containerOf(pod))
	}
	sameWithoutCreations(t, f, effects)
}

// The creation of another object is still a cause: a Role created
// for the pods is not their own creation.
func TestOwnCreationIsOnlyTheFailingChain(t *testing.T) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 1)
	v := newView(f.snapshot())
	effect := containerOf(pods[0])
	for id, own := range map[inventory.EntityID]bool{
		effect:  true,
		pods[0]: true,
		inventory.CoreID(kube.KindReplicaSet, "shop", "api-1"):    true,
		inventory.CoreID(kube.KindDeployment, "shop", "api"):      true,
		inventory.CoreID(kube.KindSecret, "shop", "api-config"):   false,
		inventory.CoreID(kube.KindDeployment, "shop", "frontend"): false,
	} {
		if got := v.ownCreation(id, effect); got != own {
			t.Errorf("ownCreation(%v) = %v, want %v", id, got, own)
		}
	}
}
