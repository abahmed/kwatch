package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// nodeRemovedArchRow says that a node removed just before a pod began
// to crash with an image built for another CPU explains it when the
// workload's pods ran on that node until it went: they ran fine there,
// and their replacements landed on nodes of another CPU because the
// removal took the nodes of theirs away (a scale-down of a pool). The
// image's own CPU fault is real but was not new; the removal is.
var nodeRemovedArchRow = Row{
	Name: RuleNodeRemovedArch,
	Cause: Side{Kind: kube.KindNode,
		Modes: []detection.Mode{ModeDeleted}},
	Link:   LinkSchedules,
	Effect: podSide(podFailures...),
	Prior:  0.85,
}

// removedArchNodeHops lead from a pod whose container crashes on a node
// of another CPU to the nodes removed shortly before it began to fail
// that its workload's pods ran on (removalTouches). Without the CPU
// mismatch, timing alone ties no pod to a removal. A removed node of
// the very CPU the pod now crashes on explains nothing: the image could
// not run there either, so the removal took no CPU of its away.
func (v *view) removedArchNodeHops(pod inventory.EntityID) []hop {
	if pod.Kind != kube.KindPod || !v.archMismatch(pod) {
		return nil
	}
	began := v.earliestSince(append([]inventory.EntityID{pod},
		v.s.Model.Related(pod, inventory.PartOf, inventory.Incoming)...))
	if !began.ok {
		return nil
	}
	var out []hop
	for _, node := range v.removedOf(kube.KindNode) {
		if _, ok := v.replacedAfter(node, began.t); ok &&
			v.removalTouches(pod, node) &&
			!v.sameArchGone(node, pod) {
			out = append(out, hop{link: LinkSchedules, to: node})
		}
	}
	return out
}

// archMismatch reports a pod one of whose containers crashes on a node
// whose CPU its image is not built for.
func (v *view) archMismatch(pod inventory.EntityID) bool {
	for _, id := range v.s.Model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		if archEvidence(v.s.Findings[id]) {
			return true
		}
	}
	return false
}

// sameArchGone reports a removed node whose CPU, handed over with its
// deletion, is the CPU the pod now crashes on. A node whose CPU is
// unknown is not judged.
func (v *view) sameArchGone(node, pod inventory.EntityID) bool {
	gone, ok := v.s.Model.(goneAttributes)
	if !ok {
		return false
	}
	arch, ok := gone.GoneAttribute(node, kube.AttrNodeArch)
	return ok && arch.AsText() != "" && arch.AsText() == v.crashArch(pod)
}

// crashArch is the CPU of the node a pod's container crashes on with
// an image built for another, from its evidence ("arm64 node n2"), or
// "".
func (v *view) crashArch(pod inventory.EntityID) string {
	for _, id := range v.s.Model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		for _, f := range v.s.Findings[id] {
			for _, e := range f.Evidence {
				if e.Label == detection.EvidenceArchNode {
					arch, _, _ := strings.Cut(e.Value, " ")
					return arch
				}
			}
		}
	}
	return ""
}
