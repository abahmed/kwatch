package explain

import (
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// snapshotRestoreRows blame the claim that is restored from a
// snapshot for the snapshot's deletion that waits.
var snapshotRestoreRows = []Row{{
	Name: RuleClaimRestoresFromSnapshot,
	Cause: Side{Kind: kube.KindPVC,
		Modes: []detection.Mode{ModeClaimPinsVolume}},
	Link: LinkUses,
	Effect: Side{Group: snapshotGroup, Kind: kindVolumeSnapshot,
		Modes: []detection.Mode{detection.ModeStuckDeleting}},
	Prior: 0.75,
}}

// sourceProtection is the finalizer the snapshot controller keeps on a
// snapshot while a claim is being restored from it.
const sourceProtection = "volumesnapshot-as-source-protection"

// restoringClaims are the claims of the snapshot's namespace that are
// still being restored from a snapshot whose deletion is stuck: Pending,
// while the snapshot keeps the finalizer that protects a source. A
// Bound claim was restored; it holds nothing (the snapshot may wait for
// its content, or for another finalizer).
func (v *view) restoringClaims(snap inventory.EntityID) []inventory.EntityID {
	if snap.Group != snapshotGroup || snap.Kind != kindVolumeSnapshot ||
		!v.hasMode(snap, []detection.Mode{detection.ModeStuckDeleting}) {
		return nil
	}
	if e, ok := v.s.Model.Entity(snap); !ok || !strings.Contains(
		attrText(e, kube.AttrFinalizers), sourceProtection) {
		return nil
	}
	var out []inventory.EntityID
	for _, claim := range v.s.Model.Entities(kube.KindPVC) {
		e, ok := v.s.Model.Entity(claim)
		if ok && claim.Namespace == snap.Namespace &&
			attrText(e, kube.AttrRestoreSnapshot) == snap.Name &&
			attrText(e, kube.AttrPhase) == string(corev1.ClaimPending) {
			out = append(out, claim)
		}
	}
	return out
}

// restoringHops lead from a snapshot whose deletion is stuck to the
// claims restored from it.
func (v *view) restoringHops(snap inventory.EntityID) []hop {
	return hopsTo(LinkUses, v.restoringClaims(snap)...)
}
