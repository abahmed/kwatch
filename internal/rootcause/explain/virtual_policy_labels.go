package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A NetworkPolicy that did not change begins to block a caller when a
// release of the caller drops the pod label the policy lets in. The
// release is the cause, whenever the policy was made.

// ModeLabelNotAllowed is a workload whose newest release lost the pod
// labels its call is let through by. A finer mode names the call, as for
// ModeBlocksCall.
const ModeLabelNotAllowed detection.Mode = "LabelNotAllowed"

var relabeledRows = []Row{{
	Name: RuleReleaseDropsAllowedLabel,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeLabelNotAllowed}},
	Link: LinkDenies,
	Effect: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: append([]detection.Mode{detection.ModeLogCallFailing},
			callerFailuresAnd(detection.ModeNotReady,
				detection.ModeProbe)...)},
	Prior: 0.85, Inside: true,
}}

// lostLabels is the workload of pod when the release before the one it
// runs would get the blocked call through, with the policies as they are
// now.
func (v *view) lostLabels(
	pod inventory.EntityID, edge blockedCall,
) (inventory.EntityID, bool) {
	owner := rootcause.TopOwner(v.s.Model, pod)
	if owner == pod || len(v.changesOf(owner)) == 0 {
		return inventory.EntityID{}, false
	}
	before, ok := v.releaseBefore(owner)
	if !ok || kube.CallBlockedAs(v.s.Model, pod, before, edge.service,
		edge.port) {
		return inventory.EntityID{}, false
	}
	return owner, true
}

// releaseBefore is the ReplicaSet of the Deployment's release before the
// newest one, by creation time.
func (v *view) releaseBefore(
	deployment inventory.EntityID,
) (inventory.Entity, bool) {
	var newest, before inventory.Entity
	found := 0
	for _, id := range v.s.Model.Related(
		deployment, inventory.OwnedBy, inventory.Incoming) {
		record, ok := v.s.Model.Entity(id)
		if !ok || id.Kind != kube.KindReplicaSet {
			continue
		}
		at := attributeTime(record, kube.AttrCreated)
		switch {
		case found == 0 || at.After(attributeTime(newest,
			kube.AttrCreated)):
			newest, before = record, newest
		case found == 1 || at.After(attributeTime(before,
			kube.AttrCreated)):
			before = record
		}
		found++
	}
	return before, found > 1
}

// relabeledModes is the pseudo mode of such a workload.
func (v *view) relabeledModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link != LinkDenies {
		return nil
	}
	pod, ok := v.unitOf(effect)
	if !ok {
		pod, ok = v.loggedCaller(effect)
	}
	edge, lost := v.relabeled[pod]
	if !ok || !lost || rootcause.TopOwner(v.s.Model, pod) != id {
		return nil
	}
	return pseudoFailing(ModeLabelNotAllowed + detection.Mode(
		"."+edge.service.Name+callPort(edge)))
}
