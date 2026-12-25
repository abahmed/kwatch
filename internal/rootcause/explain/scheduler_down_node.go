package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// downNodeNamer reads a verdict that lists the taint Kubernetes puts on a
// node that stopped answering. No one sets it, so the pod lacks no
// toleration: the node being down is what left the pod without a place.
var downNodeNamer = schedulerNamer{
	mode: ModeNamedByScheduler + ".DownNode",
	rule: RuleSchedulerNamesDownNode,
	match: func(s string) bool {
		for _, taint := range downTaints {
			if strings.Contains(s, "{"+taint) {
				return true
			}
		}
		return false
	},
	named: (*view).downNodes,
}

// downNodes are the failing nodes the pod would fit once they are back.
// The scheduler names only the first check a node fails, so a node whose
// labels or size keep the pod off anyway is not named.
func (v *view) downNodes(
	podID inventory.EntityID, _ string,
) []inventory.EntityID {
	pod, found := v.s.Model.Entity(podID)
	if !found {
		return nil
	}
	var out []inventory.EntityID
	for _, id := range v.s.Model.Entities(kube.KindNode) {
		node, ok := v.s.Model.Entity(id)
		if ok && !attrBool(node, kube.AttrUnschedulable) &&
			v.hasMode(id, []detection.Mode{detection.ModeNotReady}) &&
			v.wouldFit(pod, node, downTaints) {
			out = append(out, id)
		}
	}
	return out
}
