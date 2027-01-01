package explain

import (
	"regexp"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ruleClaimNotUsable is the row that blames a claim for the pods that
// mount it.
const ruleClaimNotUsable = "claim-not-usable"

// claimIOError is an error a program gets from a volume it cannot read
// or write, in lower-case text: an I/O error, a file system turned
// read-only, a stale or lost network mount, a damaged file system.
var claimIOError = regexp.MustCompile(`input/output error|\beio\b|` +
	`read-only file system|\berofs\b|stale (?:nfs )?file handle|` +
	`\bestale\b|transport endpoint is not connected|` +
	`structure needs cleaning`)

// claimNotWhyItEnds reports a claim matched to a pod that crashed or
// failed when nothing shows the claim ended it. A claim that is
// pending, being deleted or missing its volume keeps a pod from
// starting (Pending, ContainerCreating, a failed mount); a pod that ran
// and ended did so for its own reason, unless the claim is full or the
// pod's own output reports an I/O error on it.
func (v *view) claimNotWhyItEnds(
	claim, effect inventory.EntityID, match rowMatch,
) bool {
	if match.row.Name != ruleClaimNotUsable ||
		!match.effectMode.Within(detection.ModeCrashLoop) &&
			!match.effectMode.Within(detection.ModeFailed) {
		return false
	}
	if match.causeMode.Within(detection.ModeVolumeFull) ||
		match.causeMode.Within(detection.ModeVolumeInodes) {
		return false
	}
	return !v.claimFull(claim, effect) && !v.claimIOErrorIn(claim, effect)
}

// boundClaimWaits reports a claim matched for a wait for its volume,
// a provisioning failure or Pending, while it is Bound: the volume came,
// and the failure left over from before says nothing of what fails now.
func (v *view) boundClaimWaits(claim inventory.EntityID, match rowMatch) bool {
	if match.row.Name != ruleClaimNotUsable ||
		!match.causeMode.Within(detection.ModeVolumeProvisioningFailed) &&
			!match.causeMode.Within(detection.ModePending) {
		return false
	}
	phase, ok := v.s.Model.Attribute(claim, kube.AttrPhase)
	return ok && phase.Value.AsText() == string(corev1.ClaimBound)
}

// claimIOErrorIn reports an I/O error about the claim in the effect's
// own text (errorOnClaim).
func (v *view) claimIOErrorIn(claim, effect inventory.EntityID) bool {
	text := v.text(effect)
	if pod, ok := v.unitOf(effect); ok {
		text += " " + v.unitErrorText(pod)
	}
	lower := strings.ToLower(text)
	if !claimIOError.MatchString(lower) {
		return false
	}
	return v.errorOnClaim(claim, effect, lower,
		errorPaths(claimIOError, lower))
}
