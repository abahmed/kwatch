package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Some tools break pods on purpose and list in their status the pods
// they are acting on (kube.Target): a chaos experiment. Its object is the
// cause of what those pods do meanwhile, and of the calls that others
// make to them.

// LinkDisrupts links a tool's object, as the cause, to what it acts on.
const LinkDisrupts LinkType = "disrupts"

// ModeDisrupts is a tool's object that was acting on the effect's pod, or
// on a pod it calls, when the effect began to fail.
const ModeDisrupts detection.Mode = "Disrupts"

var disruptedRows = []Row{{
	Name: RuleDisruptedOnPurpose,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeDisrupts}},
	Link:   LinkDisrupts,
	Effect: anything,
	// The tool itself says so: over a rollout or a node.
	Prior: 0.9,
}}

// disruptorHops lead from a failing pod, or a Ready workload whose log
// reports failing calls, to the objects that act on its pods and on the
// pods behind the Service it calls.
func (v *view) disruptorHops(id inventory.EntityID) []hop {
	var pods []inventory.EntityID
	switch {
	case id.Kind == kube.KindPod:
		pods = []inventory.EntityID{id}
	case v.hasMode(id, loggedCalls):
		pods = v.ownedPods(id)
	default:
		return nil
	}
	if call, ok := v.clusterCallOf(id); ok {
		pods = append(pods, sortedKeys(v.selected(call.service))...)
	}
	var out []hop
	for _, pod := range pods {
		for _, tool := range v.s.Model.Related(
			pod, inventory.Disrupts, inventory.Incoming) {
			out = append(out, hop{link: LinkDisrupts, to: tool})
		}
	}
	return out
}

// disruptorModes is ModeDisrupts for a tool's object that existed when
// the effect began to fail.
func (v *view) disruptorModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link != LinkDisrupts {
		return nil
	}
	e, ok := v.s.Model.Entity(id)
	if !ok {
		return nil
	}
	created, known := attrTime(e, kube.AttrCreated)
	start := v.startOf(effect).t
	if known && !start.IsZero() &&
		created.After(start.Add(TemporalSlack)) {
		return nil
	}
	return pseudoFailing(ModeDisrupts)
}
