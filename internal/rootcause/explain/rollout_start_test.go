package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/detectors"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// startSetup says how the previous revision of startFixture fares.
type startSetup struct {
	oldReady, oldFails bool
}

// startFixture rolls shop/api from ReplicaSet api-1 (revision 1, seen at
// t0, one pod) to api-2 (revision 2, seen with the release at +5m, one
// pod). The old pod is ready when oldReady and crash-loops when
// oldFails. It returns the Deployment and the new pod, which the test
// makes fail.
func startFixture(
	t *testing.T, s startSetup,
) (*fixture, inventory.EntityID, inventory.EntityID) {
	f := newFixture(t)
	dep := inventory.CoreID(kube.KindDeployment, "shop", "api")
	f.add(dep)
	var pods []inventory.EntityID
	for i, revision := range []string{"1", "2"} {
		rs := inventory.CoreID(kube.KindReplicaSet, "shop", "api-"+revision)
		if _, err := f.model.Apply(inventory.Observation{
			Kind: inventory.Observed, Source: "test", Entity: rs,
			At: t0.Add(time.Duration(i*5) * time.Minute),
			Attributes: map[string]inventory.Value{
				kube.AttrRevision: inventory.Text(revision)}}); err != nil {
			t.Fatal(err)
		}
		f.relate(rs, inventory.OwnedBy, dep)
		pod := inventory.CoreID(kube.KindPod, "shop", "api-"+revision+"-x")
		f.add(pod, containerOf(pod))
		f.relate(pod, inventory.OwnedBy, rs)
		f.relate(containerOf(pod), inventory.PartOf, pod)
		pods = append(pods, pod)
	}
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: pods[0],
		Attributes: map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(s.oldReady)}})
	if s.oldFails {
		f.fail(containerOf(pods[0]), detection.ModeCrashLoop, failingH, 7,
			"")
	}
	f.change(dep, 5, "containers[app].command")
	return f, dep, pods[1]
}

// startFailure is a way the new pod of startFixture fails to start: the
// mode, and whether its container (not the pod) shows it.
type startFailure struct {
	mode      detection.Mode
	container bool
}

var startFailures = []startFailure{
	{modeRunContainerError, true},
	{detection.ModePending, false},
	{modeFailedMount, false},
	{detection.ModeAdmissionRejected + ".SysctlForbidden", false},
}

// fail makes the new pod fail to start in the failure's way and
// returns the failing entity.
func (s startFailure) fail(
	f *fixture, pod inventory.EntityID,
) inventory.EntityID {
	id := pod
	if s.container {
		id = containerOf(pod)
	}
	f.fail(id, s.mode, failingH, 6, "")
	return id
}

// rolloutRowOf is the row the Deployment's release explains effect with,
// or "" when none does.
func rolloutRowOf(f *fixture, dep, effect inventory.EntityID) string {
	v := newView(f.snapshot())
	match, ok := bestRow(propagation, v.causeState(dep, effect, LinkOwns),
		LinkOwns, v.effectState(effect))
	if !ok {
		return ""
	}
	return match.row.Name
}

// A pod of the new revision that cannot start while the previous one
// serves is the release's doing, whichever way it fails to start.
func TestRolloutExplainsANewPodThatCannotStart(t *testing.T) {
	for _, failure := range startFailures {
		t.Run(string(failure.mode), func(t *testing.T) {
			f, dep, pod := startFixture(t, startSetup{oldReady: true})
			effect := failure.fail(f, pod)

			c := requireCause(t, f.explain(), effect, dep.String())

			if c.Row != RuleRollout {
				t.Fatalf("row = %s, want %s", c.Row, RuleRollout)
			}
		})
	}
}

// The twins: without a previous revision that served, or with one whose
// pod fails too, the start failure is not read as the release's.
func TestRolloutStartNeedsAHealthyPreviousRevision(t *testing.T) {
	for name, setup := range map[string]startSetup{
		"previous never ready": {},
		"previous fails":       {oldReady: true, oldFails: true},
	} {
		for _, failure := range startFailures {
			t.Run(name+"/"+string(failure.mode), func(t *testing.T) {
				f, dep, pod := startFixture(t, setup)
				effect := failure.fail(f, pod)

				if row := rolloutRowOf(f, dep, effect); row == RuleRollout {
					t.Fatalf("the release explains %s", effect)
				}
			})
		}
	}
}

// A pod the scheduler cannot place although some node could take it
// waits on the cluster, not on its template. One whose request exceeds
// every node is the template's.
func TestRolloutStartTakesAnUnschedulablePodOnlyWhenNoNodeFits(
	t *testing.T,
) {
	for _, exceeds := range []bool{false, true} {
		f, dep, pod := startFixture(t, startSetup{oldReady: true})
		f.fail(pod, detection.ModeUnschedulable, degradedH, 6,
			"0/2 nodes are available: 2 Insufficient cpu.")
		if exceeds {
			finding := &f.findings[pod][0]
			finding.Evidence = append(finding.Evidence, detection.Evidence{
				Label: detectors.LabelExceedsNodes, Value: "6 CPU"})
		}

		row := rolloutRowOf(f, dep, pod)

		if got := row == RuleRollout; got != exceeds {
			t.Errorf("request exceeds every node %v: row %q", exceeds, row)
		}
	}
}
