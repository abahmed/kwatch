package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// LinkFillsPodSlots links a pod the scheduler cannot place, because
// every node is at its pod limit, to the workload whose pods fill
// those nodes.
const LinkFillsPodSlots LinkType = "fills-pod-slots"

// ModeFillsPodSlots is the pseudo mode of a failing workload whose new
// pods hold most of the pod slots of nodes the scheduler finds full.
const ModeFillsPodSlots detection.Mode = "FillsPodSlots"

// tooManyPods is the scheduler's reason for a node at its pod limit.
const tooManyPods = "Too many pods"

// podSlotRow blames the one failing workload whose own new pods fill
// the nodes for the pods the scheduler cannot place. Above the
// scheduler-capacity row (0.7), which knows only that nodes are full.
var podSlotRow = Row{
	Name: RuleOwnerFillsPodSlots,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeFillsPodSlots}},
	Link:   LinkFillsPodSlots,
	Effect: podSide(detection.ModePending, detection.ModeUnschedulable),
	Prior:  0.8,
}

// FillsReason reports a scheduling reason that a cause found by row
// produced: the pods of a workload that fills every node's pod slots
// are why the scheduler says "Too many pods". The reason is a step of
// that cause's chain, never a second explanation of it.
func FillsReason(row string, reason inventory.EntityID) bool {
	return row == RuleOwnerFillsPodSlots &&
		reason == inventory.CoreID(KindScheduling, "", tooManyPods)
}

// podSlotTally counts the live pods on every node, per top owner.
type podSlotTally struct {
	total int
	// top is the owner holding most of the pods, and pods its pods.
	top  inventory.EntityID
	pods []inventory.EntityID
	// held counts top's pods created during its failure (newPods);
	// zero when it does not fail.
	held int
}

// podSlotHops lead from a pod waiting for a node that every node
// refuses as full to the workload that fills them.
func (v *view) podSlotHops(pod inventory.EntityID) []hop {
	holder, ok := v.podSlotHolder(pod)
	if !ok {
		return nil
	}
	return []hop{{link: LinkFillsPodSlots, to: holder}}
}

// podSlotModes is ModeFillsPodSlots for the end of a fills-pod-slots
// hop, as seen from the waiting pod.
func (v *view) podSlotModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link != LinkFillsPodSlots {
		return nil
	}
	if holder, ok := v.podSlotHolder(effect); ok && holder == id {
		return pseudoFailing(ModeFillsPodSlots)
	}
	return nil
}

// podSlotHolder is the workload that fills the nodes the pod cannot be
// placed on: the scheduler refused every node of the cluster for
// "Too many pods", and one other workload, failing, holds more than
// half of the live pods on them with pods created during its failure.
// Two workloads cannot both hold more than half.
func (v *view) podSlotHolder(
	pod inventory.EntityID,
) (inventory.EntityID, bool) {
	if pod.Kind != kube.KindPod || !v.hasMode(pod, []detection.Mode{
		detection.ModePending, detection.ModeUnschedulable}) ||
		!v.everyNodeFull(pod) {
		return inventory.EntityID{}, false
	}
	tally := v.podSlotCount()
	if tally.top == (inventory.EntityID{}) ||
		tally.top == rootcause.TopOwner(v.s.Model, pod) {
		return inventory.EntityID{}, false
	}
	v.gate(pod, tally.top)
	for _, held := range tally.pods {
		v.gate(pod, held)
	}
	if float64(tally.held) <= float64(tally.total)*SharedFactorMinShare {
		return inventory.EntityID{}, false
	}
	return tally.top, true
}

// everyNodeFull reports a scheduler verdict on the pod that refuses
// every node of the cluster for its pod limit.
func (v *view) everyNodeFull(pod inventory.EntityID) bool {
	nodes := len(v.s.Model.Entities(kube.KindNode))
	for _, f := range v.s.Findings[pod] {
		for _, e := range f.Evidence {
			if e.Label != "scheduler" {
				continue
			}
			blockers, total := kube.ParseSchedulerMessage(e.Value)
			for _, b := range blockers {
				if b.Reason == tooManyPods && b.Nodes == total &&
					total == nodes && total > 0 {
					return true
				}
			}
		}
	}
	return false
}

// podSlotCount tallies the live pods of every node once per solve.
func (v *view) podSlotCount() *podSlotTally {
	if v.slots != nil {
		return v.slots
	}
	byTop := map[inventory.EntityID][]inventory.EntityID{}
	tally := &podSlotTally{}
	for _, node := range v.s.Model.Entities(kube.KindNode) {
		for _, pod := range v.s.Model.Related(node, inventory.RunsOn,
			inventory.Incoming) {
			if !v.livePod(pod) {
				continue
			}
			top := rootcause.TopOwner(v.s.Model, pod)
			byTop[top] = append(byTop[top], pod)
			tally.total++
		}
	}
	for _, top := range sortedKeys(byTop) {
		if len(byTop[top]) > len(tally.pods) {
			tally.top, tally.pods = top, byTop[top]
		}
	}
	if onset, ok := v.ownerOnset(tally.top); ok {
		tally.held = v.createdSince(tally.pods,
			onset.Add(-v.s.window()))
	}
	v.slots = tally
	return tally
}

// livePod reports a pod that holds a slot on its node: it has not
// finished.
func (v *view) livePod(pod inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(pod)
	if !ok {
		return false
	}
	phase := attrText(e, kube.AttrPhase)
	return phase != "Succeeded" && phase != "Failed"
}

// ownerOnset is when the workload, its pods or their containers began
// to fail, from their unhealthy findings; false when none fails.
func (v *view) ownerOnset(top inventory.EntityID) (time.Time, bool) {
	var onset time.Time
	found := false
	for id, findings := range v.s.Findings {
		if id.Kind == kube.KindNode ||
			rootcause.TopOwner(v.s.Model, id) != top {
			continue
		}
		for _, f := range findings {
			if unhealthy(f) && (!found || f.Since.Before(onset)) {
				onset, found = f.Since, true
			}
		}
	}
	return onset, found
}

// createdSince counts the pods created at or after from. The caller
// passes the owner's onset less the causal window: a pod is created
// before it can fail, and a finding is raised minutes after that, so a
// pod made in the window before is part of the failure. One running
// long before is not.
func (v *view) createdSince(
	pods []inventory.EntityID, from time.Time,
) int {
	n := 0
	for _, pod := range pods {
		e, ok := v.s.Model.Entity(pod)
		if !ok {
			continue
		}
		if created, ok := attrTime(e, kube.AttrCreated); ok &&
			!created.Before(from) {
			n++
		}
	}
	return n
}
