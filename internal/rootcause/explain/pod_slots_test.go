package explain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// fullNodes is the scheduler's verdict for a pod when both nodes of
// the fixture are at their pod limit.
const fullNodes = "0/2 nodes are available: 2 Too many pods. " +
	"preemption: 0/2 nodes are available: 2 No preemption victims " +
	"found for incoming pod."

// filler adds a workload of n live pods spread over nodes, created at
// minute created, and fails them from minute 4 when failing is set.
func filler(
	f *fixture, name string, n, created int, failing bool,
	nodes ...inventory.EntityID,
) []inventory.EntityID {
	pods := f.workload("batch", name, n, nodes...)
	for _, pod := range pods {
		f.observe(pod, map[string]inventory.Value{
			kube.AttrPhase: inventory.Text("Running"),
			kube.AttrCreated: inventory.Time(
				t0.Add(time.Duration(created) * time.Minute))})
		if failing {
			f.fail(pod, detection.ModeNotReady, failingH, 4, "")
		}
	}
	return pods
}

// waiting adds a replica of shop/api that the scheduler refuses with
// verdict, beside one running replica on node, and returns it.
func waiting(
	f *fixture, verdict string, node inventory.EntityID,
) inventory.EntityID {
	f.workload("shop", "api", 1, node)
	pod := inventory.CoreID(kube.KindPod, "shop", "api-1-9")
	f.add(pod)
	f.relate(pod, inventory.OwnedBy,
		inventory.CoreID(kube.KindReplicaSet, "shop", "api-1"))
	f.findings[pod] = append(f.findings[pod], detection.Finding{
		Entity: pod, Mode: detection.ModeUnschedulable, Health: degradedH,
		Since: t0.Add(5 * time.Minute), Evidence: []detection.Evidence{{
			Label: "scheduler", Value: verdict}},
	})
	return pod
}

// slotCase fills both nodes with a failing burst of six new pods and
// leaves a replica of shop/api waiting for "Too many pods".
func slotCase(f *fixture) inventory.EntityID {
	nodes := f.nodes("zone-a", "n1", "n2")
	filler(f, "burst", 6, 1, true, nodes...)
	return waiting(f, fullNodes, nodes[0])
}

var podSlotRowCases = []rowCase{
	{row: RuleOwnerFillsPodSlots, want: "deployment/batch/burst",
		build: slotCase},
}

// The one failing workload whose new pods hold most slots of the full
// nodes is the cause of every pod waiting for them.
func TestPodSlotHolderExplainsTheWaitingPods(t *testing.T) {
	f := newFixture(t)
	effect := slotCase(f)

	c := requireCause(t, f.explain(), effect, "deployment/batch/burst")

	if c.Row != RuleOwnerFillsPodSlots {
		t.Fatalf("row = %s", c.Row)
	}
}

// Without one failing owner of new pods holding most slots of every
// node the scheduler refused, the scheduler's verdict stays the cause.
func TestPodSlotHolderNeedsOneFailingOwnerOfNewPods(t *testing.T) {
	cases := map[string]func(*fixture) inventory.EntityID{
		"two owners share the slots": func(f *fixture) inventory.EntityID {
			nodes := f.nodes("zone-a", "n1", "n2")
			filler(f, "burst", 3, 1, true, nodes...)
			filler(f, "train", 3, 1, true, nodes...)
			return waiting(f, fullNodes, nodes[0])
		},
		"the owner does not fail": func(f *fixture) inventory.EntityID {
			nodes := f.nodes("zone-a", "n1", "n2")
			filler(f, "burst", 6, 1, false, nodes...)
			return waiting(f, fullNodes, nodes[0])
		},
		"only advice about it": func(f *fixture) inventory.EntityID {
			nodes := f.nodes("zone-a", "n1", "n2")
			filler(f, "burst", 6, 1, false, nodes...)
			owner := inventory.CoreID(kube.KindDeployment, "batch", "burst")
			f.findings[owner] = append(f.findings[owner],
				detection.Finding{Entity: owner, Mode: "Risk.NoMemoryLimit",
					Health: degradedH, Advisory: true, Since: t0})
			return waiting(f, fullNodes, nodes[0])
		},
		"its pods ran long before": func(f *fixture) inventory.EntityID {
			nodes := f.nodes("zone-a", "n1", "n2")
			filler(f, "burst", 6, -600, true, nodes...)
			return waiting(f, fullNodes, nodes[0])
		},
		"its pods finished": func(f *fixture) inventory.EntityID {
			nodes := f.nodes("zone-a", "n1", "n2")
			for _, pod := range filler(f, "burst", 6, 1, true, nodes...) {
				f.observe(pod, map[string]inventory.Value{
					kube.AttrPhase: inventory.Text("Succeeded"),
					kube.AttrCreated: inventory.Time(
						t0.Add(time.Minute))})
			}
			return waiting(f, fullNodes, nodes[0])
		},
		"a node is not full": func(f *fixture) inventory.EntityID {
			nodes := f.nodes("zone-a", "n1", "n2", "n3")
			filler(f, "burst", 6, 1, true, nodes[:2]...)
			return waiting(f, fullNodes, nodes[0])
		},
		"another reason": func(f *fixture) inventory.EntityID {
			nodes := f.nodes("zone-a", "n1", "n2")
			filler(f, "burst", 6, 1, true, nodes...)
			return waiting(f, "0/2 nodes are available: 2 Insufficient "+
				"memory.", nodes[0])
		},
		"its own pods fill them": func(f *fixture) inventory.EntityID {
			nodes := f.nodes("zone-a", "n1", "n2")
			effect := waiting(f, fullNodes, nodes[0])
			for i := 0; i < 6; i++ {
				pod := inventory.CoreID(kube.KindPod, "shop",
					"api-1-"+string(rune('a'+i)))
				f.relate(pod, inventory.OwnedBy,
					inventory.CoreID(kube.KindReplicaSet, "shop", "api-1"))
				f.relate(pod, inventory.RunsOn, nodes[i%2])
				f.observe(pod, map[string]inventory.Value{
					kube.AttrPhase:   inventory.Text("Running"),
					kube.AttrCreated: inventory.Time(t0)})
				f.fail(pod, detection.ModeNotReady, failingH, 4, "")
			}
			return effect
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			effect := build(f)

			if holder, ok := newView(f.snapshot()).podSlotHolder(
				effect); ok {
				t.Fatalf("pod slot holder found: %s", holder)
			}
			if c, ok := f.explain().CauseOf(effect); ok &&
				c.Row == RuleOwnerFillsPodSlots {
				t.Fatalf("pod slots blamed on %s", c.Root)
			}
		})
	}
}

// The row outranks the scheduler's verdict it refines: both cover the
// same waiting pods, and the holder is the more specific cause.
func TestPodSlotRowOutranksSchedulerCapacity(t *testing.T) {
	priors := map[string]float64{}
	for _, row := range Table() {
		priors[row.Name] = row.Prior
	}
	if priors[RuleOwnerFillsPodSlots] <= priors["scheduler-capacity"] {
		t.Fatalf("prior %v must exceed scheduler-capacity's %v",
			priors[RuleOwnerFillsPodSlots], priors["scheduler-capacity"])
	}
}

// "Too many pods" is what a workload that fills the pod slots produces:
// a step of that cause, never a rival of it. Another reason, or another
// row, is not.
func TestFillsReasonIsTheTooManyPodsOfThePodSlotRow(t *testing.T) {
	tooMany := inventory.CoreID(KindScheduling, "", "Too many pods")
	cpu := inventory.CoreID(KindScheduling, "", "Insufficient cpu")

	assert.True(t, FillsReason(RuleOwnerFillsPodSlots, tooMany))
	assert.False(t, FillsReason(RuleOwnerFillsPodSlots, cpu))
	assert.False(t, FillsReason("scheduler-capacity", tooMany))
}
