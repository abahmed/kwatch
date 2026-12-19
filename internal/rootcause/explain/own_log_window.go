package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// changeWindowIncomplete reports that kwatch may have missed the change
// that broke unit, so a line that only says how the program fails is
// not read as the cause. Every class is held back, because each can be
// the effect of a change upstream of the workload: a config edit,
// another workload taking a host port, a migration run elsewhere.
// The window is incomplete when a stale watch got through again after
// the failure began (a relist after the TTL, a watch gap), or when the
// pod existed before kwatch began watching and the failure began less
// than the causal window after it (a late start): nothing says how its
// setup came to be, or what was edited since.
func (v *view) changeWindowIncomplete(unit inventory.EntityID) bool {
	if !v.hasUpstreamObjects(unit) {
		return false
	}
	var onset timeValue
	for _, f := range v.unitFindings(unit) {
		if !f.Since.IsZero() {
			onset = onset.earlier(f.Since)
		}
	}
	if !onset.ok {
		return true
	}
	for _, at := range v.s.Resynced {
		if !at.Before(onset.t) {
			return true
		}
	}
	return v.unitPredatesStart(unit) &&
		onset.t.Add(-v.s.window()).Before(v.s.Started)
}

// hasUpstreamObjects reports that the pod, or the workload on top of
// it, reads an object (a ConfigMap, a Secret, a claim, an account) or is
// deployed or managed by one (a release): an edit of it, unseen, is what
// the line may be the effect of. A workload that reads nothing else has
// no such edit to miss.
func (v *view) hasUpstreamObjects(unit inventory.EntityID) bool {
	owner := rootcause.TopOwner(v.s.Model, unit)
	for _, id := range []inventory.EntityID{unit, owner} {
		for _, rel := range []inventory.RelationType{inventory.References,
			inventory.DeployedBy, inventory.ManagedBy} {
			if len(v.s.Model.Related(id, rel, inventory.Outgoing)) > 0 {
				return true
			}
		}
	}
	return false
}

// unitPredatesStart reports a pod created before kwatch began watching:
// its setup, and every edit of what it reads since, happened out of
// sight.
func (v *view) unitPredatesStart(unit inventory.EntityID) bool {
	entity, ok := v.s.Model.Entity(unit)
	if !ok || unit.Kind != kube.KindPod {
		return false
	}
	created := attributeTime(entity, kube.AttrCreated)
	return !created.IsZero() && v.predatesStart(created)
}
