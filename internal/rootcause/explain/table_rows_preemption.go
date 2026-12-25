package explain

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// LinkPreemptedBy links a preempted pod to the workload of the pod the
// scheduler put in its place.
const LinkPreemptedBy LinkType = "preempted-by"

// ModePreempting is the pseudo mode of a workload whose pods preempted
// others. The workload itself is healthy; it is the cause because its
// priority took the capacity.
const ModePreempting detection.Mode = "Preempting"

// RowPreemptor names the row that blames a workload for the pods it
// preempted. A message about it speaks of the victims, not of the
// preemptor.
const RowPreemptor = "preemptor"

// preemptionRows blame the workload that preempted pods. Many victims of
// one preemptor become one incident rooted at that workload.
var preemptionRows = []Row{
	{
		Name: RowPreemptor,
		Cause: Side{Kind: AnyKind,
			Modes: []detection.Mode{ModePreempting}},
		Link: LinkPreemptedBy,
		Effect: podSide(detection.ModePreempted, detection.ModePending,
			detection.ModeUnschedulable),
		Prior: 0.8,
	},
}

// preemptionHops lead from a preempted pod to the workload of its
// preemptor, when the scheduler's message named a pod the model holds. A
// replacement that cannot be scheduled leads to the same workload, so
// the victims and their stuck replacements are one incident.
func (v *view) preemptionHops(pod inventory.EntityID) []hop {
	if v.hasMode(pod, []detection.Mode{detection.ModePreempted}) {
		return v.preemptorHop(pod, pod)
	}
	if !v.hasMode(pod, []detection.Mode{
		detection.ModePending, detection.ModeUnschedulable}) {
		return nil
	}
	for _, sibling := range v.workloadPods(pod) {
		if hops := v.preemptorHop(pod, sibling); len(hops) > 0 {
			return hops
		}
	}
	return nil
}

// preemptorHop is the hop from pod to the workload that preempted
// victim, if victim was preempted and that workload is not pod's own.
// When that workload's own pods were preempted first, the hop goes on
// to the workload that began the chain.
func (v *view) preemptorHop(pod, victim inventory.EntityID) []hop {
	own := rootcause.TopOwner(v.s.Model, pod)
	for _, f := range v.s.Findings[victim] {
		top, ok := v.findingPreemptor(f)
		if !ok {
			continue
		}
		top = v.firstPreemptor(top, f.Since)
		if top != own {
			return []hop{{link: LinkPreemptedBy, to: top}}
		}
	}
	return nil
}

// findingPreemptor is the workload of the pod a preemption finding
// names, when the model holds that pod.
func (v *view) findingPreemptor(
	f detection.Finding) (inventory.EntityID, bool) {
	if f.Mode != detection.ModePreempted {
		return inventory.EntityID{}, false
	}
	name := evidenceValue(f, detection.EvidencePreemptor)
	ns, short, ok := strings.Cut(name, "/")
	preemptor := inventory.CoreID(kube.KindPod, ns, short)
	if !ok || !v.s.Model.Exists(preemptor) {
		return inventory.EntityID{}, false
	}
	return rootcause.TopOwner(v.s.Model, preemptor), true
}

// firstPreemptor follows preempted-by links from top while its own pods
// were preempted by another workload no later than the preemption it
// caused, and stops at a workload seen before.
func (v *view) firstPreemptor(top inventory.EntityID,
	by time.Time) inventory.EntityID {
	seen := map[inventory.EntityID]bool{top: true}
	for {
		next, at, ok := v.workloadPreemptor(top, by)
		if !ok || seen[next] {
			return top
		}
		seen[next] = true
		top, by = next, at
	}
}

// workloadPreemptor is the other workload that preempted a pod of top
// no later than by, and when.
func (v *view) workloadPreemptor(top inventory.EntityID,
	by time.Time) (inventory.EntityID, time.Time, bool) {
	for _, pod := range v.podsUnder(top) {
		next, at, ok := v.podPreemptor(pod)
		if ok && next != top && !at.After(by) {
			return next, at, true
		}
	}
	return inventory.EntityID{}, time.Time{}, false
}

// podPreemptor is the workload that preempted pod, and when: from its
// finding, else from the scheduler's words its DisruptionTarget
// condition keeps once the finding has aged out.
func (v *view) podPreemptor(
	pod inventory.EntityID) (inventory.EntityID, time.Time, bool) {
	for _, f := range v.s.Findings[pod] {
		if top, ok := v.findingPreemptor(f); ok {
			return top, f.Since, true
		}
	}
	return v.conditionPreemptor(pod)
}

// preemptionModes is ModePreempting for the end of a preempted-by hop.
func preemptionModes(_, _ inventory.EntityID, link LinkType) []modeHealth {
	if link != LinkPreemptedBy {
		return nil
	}
	return pseudoFailing(ModePreempting)
}

func evidenceValue(f detection.Finding, label string) string {
	for _, e := range f.Evidence {
		if e.Label == label {
			return e.Value
		}
	}
	return ""
}
