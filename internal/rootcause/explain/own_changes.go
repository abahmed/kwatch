package explain

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ownCreation reports whether id is the failing effect itself, its pod
// or an owner of that pod: a Job and the pods it creates, a Deployment
// and its ReplicaSet. An object's own creation is never a cause of its
// own failure: it is how the failing thing came to be, and blaming it
// would turn every new object that fails into a confirmed cause.
func (v *view) ownCreation(id, effect inventory.EntityID) bool {
	if id == effect {
		return true
	}
	unit := effect
	if pod, ok := v.podOf(effect); ok {
		unit = pod
	}
	if id == unit {
		return true
	}
	for _, owner := range rootcause.OwnerChain(v.s.Model, unit) {
		if owner == id {
			return true
		}
	}
	return false
}

// createdItsEffects reports a candidate every effect of which is its
// own creation (ownCreation): its creation supports nothing.
func (v *view) createdItsEffects(
	id inventory.EntityID, effects []inventory.EntityID,
) bool {
	for _, effect := range effects {
		if !v.ownCreation(id, effect) {
			return false
		}
	}
	return len(effects) > 0
}

// repeatsEarlierFailure reports a pod template change of workload id
// whose new pods fail the way its pods already failed before it: a fix
// attempt that did not work, not what broke the workload. Blaming it
// would swing the cause from the workload to its own rollout while the
// rollout runs, and back when it ends. A change after which the pods
// fail in a new way is still a cause.
func (v *view) repeatsEarlierFailure(
	id inventory.EntityID, change inventory.Change,
) bool {
	if change.Created || change.Deleted || !templateEdit(change) ||
		!slices.Contains(kube.WorkloadKinds, id.Kind) {
		return false
	}
	before, after := v.podFailures(id, change.At)
	for mode := range after {
		if before[mode] {
			return true
		}
	}
	return false
}

// podFailures are the failure modes of workload id's pods and their
// containers that began before at, and those that began at or after it.
func (v *view) podFailures(
	id inventory.EntityID, at time.Time,
) (before, after map[detection.Mode]bool) {
	before, after = map[detection.Mode]bool{}, map[detection.Mode]bool{}
	for _, pod := range rootcause.OwnedPods(v.s.Model, id) {
		units := append([]inventory.EntityID{pod}, v.s.Model.Related(pod,
			inventory.PartOf, inventory.Incoming)...)
		for _, unit := range units {
			v.sortFailures(unit, at, before, after)
		}
	}
	return before, after
}

// sortFailures files the modes of unit's failures into those that
// began before at and those that began at or after it.
func (v *view) sortFailures(
	unit inventory.EntityID, at time.Time,
	before, after map[detection.Mode]bool,
) {
	for _, f := range v.s.Findings[unit] {
		switch {
		case !unhealthy(f) || f.Since.IsZero():
		case f.Since.Before(at):
			before[modeOf(f)] = true
		default:
			after[modeOf(f)] = true
		}
	}
}

// modeOf is a finding's mode, or its reason when it has none.
func modeOf(f detection.Finding) detection.Mode {
	if f.Mode != "" {
		return f.Mode
	}
	return detection.Mode(f.Reason)
}
