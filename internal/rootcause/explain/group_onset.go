package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// groupBeganLate reports a zone or node pool that began failing more
// than TemporalExclusion after the workload of effect was already
// failing. A group outage explains what it broke, not a workload that
// was down long before it: a cause cannot begin after its effect. The
// workload is judged, not the effect, because a pod recreated on the
// group's nodes is a new object of an old failure. As in scoreTemporal,
// a start stamped when kwatch began is not compared with a failure the
// cluster dated before it.
func (v *view) groupBeganLate(group, effect inventory.EntityID) bool {
	if !isTopology(group) {
		return false
	}
	start := v.groupStart(group)
	onset := v.workloadOnset(v.workloadOf(effect))
	if !start.ok || !onset.ok ||
		v.observedAtStart(start.t) && v.predatesStart(onset.t) {
		return false
	}
	return start.t.After(onset.t.Add(TemporalExclusion))
}

// workloadOnset is when workload began failing: its earliest unhealthy
// finding, or earlier when the cluster dates it so. A Deployment's
// Available condition turned False when it last fell short; a restart
// of kwatch or a recreated pod gives the findings a fresh start, but
// the condition keeps the date of the old failure.
func (v *view) workloadOnset(workload inventory.EntityID) timeValue {
	onset := v.earliestSince([]inventory.EntityID{workload})
	e, ok := v.s.Model.Entity(workload)
	key := kube.ConditionKey("Available")
	if !ok || attrText(e, key) != "False" {
		return onset
	}
	if at, ok := attrTime(e, key+kube.AttrConditionSince); ok {
		onset = onset.earlier(at)
	}
	return onset
}

// reachRefusal is why a cause reached through r may not explain effect,
// or "" when it may (throughHealthyNode, groupBeganLate,
// throughUnrelatedGate).
func (v *view) reachRefusal(
	r reach, effect inventory.EntityID, cause state,
) string {
	switch {
	case v.throughHealthyNode(r) && !sharedFactorOnlyState(cause):
		return "the node between it and " + effect.String() +
			" is healthy"
	case v.groupBeganLate(r.id, effect):
		return "it began after the workload of " + effect.String() +
			" was already failing"
	case v.throughUnrelatedGate(r, effect):
		return "what stopped " + effect.String() +
			" is not what lies between them"
	}
	return ""
}
