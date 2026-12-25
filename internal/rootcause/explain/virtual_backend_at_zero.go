package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A workload held at zero replicas is no failure by itself: it may be
// parked on purpose. Calls that fail because nothing answers behind its
// Service make it one, whenever and by whomever it was set to zero.

// ModeBackendAtZero is a workload with zero replicas behind the Service
// the effect calls. A finer mode names the Service like
// ModeBackendsFailing.
const ModeBackendAtZero detection.Mode = "BackendAtZero"

var backendAtZeroRows = []Row{
	{
		Name: RuleCalledServiceBackendAtZero,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeBackendAtZero}},
		Link:   LinkBacks,
		Effect: Side{Kind: kube.KindPod, Modes: callerOrMount},
		Prior:  0.7,
	},
	{
		Name: RuleCalledServiceBackendAtZero,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeBackendAtZero}},
		Link:   LinkBacks,
		Effect: Side{Group: AnyGroup, Kind: AnyKind, Modes: loggedCalls},
		Prior:  0.7,
	},
}

// heldAtZero reports a workload whose spec asks for zero replicas and
// that has no pod left. One an edit scaled down just now is left to the
// row that names the edit.
func (v *view) heldAtZero(id inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(id)
	if !ok || !slices.Contains(workloadKinds, id.Kind) {
		return false
	}
	for _, change := range v.changesOf(id) {
		if !change.Created {
			return false
		}
	}
	replicas, known := attrNumber(e, kube.AttrReplicas)
	return known && replicas == 0 &&
		len(rootcause.OwnedPods(v.s.Model, id)) == 0
}

// replicasPlace is the replica count to raise.
func (s Snapshot) replicasPlace(c Cause) *detection.Place {
	return objectPlace(c.Root, replicasField, "0")
}

// backendAtZero reports a Service whose every workload is held at zero.
func (v *view) backendAtZero(service inventory.EntityID) bool {
	owners := v.backendOwners(service)
	for _, owner := range owners {
		if !v.heldAtZero(owner) {
			return false
		}
	}
	return len(owners) > 0
}
