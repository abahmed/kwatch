package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// kindResourceClaim is the entity kind of a ResourceClaim (dynamic
// resource allocation).
var kindResourceClaim = kube.KindFor("ResourceClaim")

// claimRows blame a device claim nothing could satisfy for the pod that
// waits for it.
var claimRows = []Row{{
	Name: "resource-claim-unallocated",
	Cause: Side{Group: AnyGroup, Kind: kindResourceClaim,
		Modes: []detection.Mode{detection.ModeDeviceUnallocated}},
	Link:   LinkUses,
	Effect: podSide(detection.ModePending, detection.ModeUnschedulable),
	Prior:  0.8,
}}

// claimsUnallocated is the scheduler's wording for a pod whose device
// claims it could not allocate.
const claimsUnallocated = "cannot allocate all claims"

// ownedClaims lists the ResourceClaims a pod owns.
func (v *view) ownedClaims(pod inventory.EntityID) []inventory.EntityID {
	var out []inventory.EntityID
	for _, claim := range v.s.Model.Related(
		pod, inventory.OwnedBy, inventory.Incoming,
	) {
		if claim.Kind == kindResourceClaim {
			out = append(out, claim)
		}
	}
	return out
}

// claimNamed reports a pod whose scheduler message says its device
// claims could not be allocated while the pod owns such a claim: the
// claim is the cause from the first message, before it has a finding
// of its own.
func (v *view) claimNamed(pod inventory.EntityID) bool {
	reason, ok := v.schedulerVerdict(pod)
	return ok && strings.Contains(reason, claimsUnallocated) &&
		len(v.ownedClaims(pod)) > 0
}

// claimUnallocatedModes is the pseudo mode of a claim the scheduler
// names as unallocated for the effect pod, while the claim reports
// nothing yet.
func (v *view) claimUnallocatedModes(
	claim, effect inventory.EntityID, link LinkType,
) []modeHealth {
	pod, ok := v.unitOf(effect)
	if link != LinkUses || !ok || !v.claimNamed(pod) ||
		!containsID(v.ownedClaims(pod), claim) ||
		v.hasMode(claim, []detection.Mode{detection.ModeDeviceUnallocated}) {
		return nil
	}
	return pseudoFailing(detection.ModeDeviceUnallocated)
}

// claimHops lead from a pod that has not started to the ResourceClaims
// it owns. The claim speaks for itself: it is a cause while it has its
// own unallocated finding or the scheduler names it.
func (v *view) claimHops(pod inventory.EntityID) []hop {
	if !v.hasMode(pod, []detection.Mode{
		detection.ModePending, detection.ModeUnschedulable}) {
		return nil
	}
	return hopsTo(LinkUses, v.ownedClaims(pod)...)
}
