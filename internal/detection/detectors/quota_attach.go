package detectors

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// quotaCreators are the kinds whose controllers record FailedCreate when
// the API server refuses the pods they ask for.
var quotaCreators = []inventory.Kind{
	kube.KindReplicaSet, kube.KindStatefulSet, kube.KindDaemonSet,
	kube.KindJob, kube.KindDeployment, kube.KindService, kube.KindPod,
}

// quotaRefusalReasons are the event reasons controllers record when a
// create is refused: pods (FailedCreate), a Deployment's ReplicaSet
// and a Service's EndpointSlices.
var quotaRefusalReasons = []string{
	"FailedCreate", "ReplicaSetCreateError",
	"FailedToUpdateEndpointSlices", "FailedToCreateEndpointSlice",
	"FailedScheduling",
}

// claimWaitText is what the scheduler says of a pod whose generic
// ephemeral volume claim was not created: the claim create is refused.
const claimWaitText = "waiting for ephemeral volume controller to create"

// quotaRefusalText is what the API server says when a quota refuses a
// create: "... is forbidden: exceeded quota: NAME, requested: ...".
const quotaRefusalText = "exceeded quota: "

// quotaRejectText is what it says when a quota's scope demands fields
// the pod leaves out: "... is forbidden: failed quota: NAME: must
// specify limits.cpu".
const quotaRejectText = "failed quota: "

// IsQuotaRefusal reports whether an event on a controller says the API
// server refused its create because a quota would be exceeded. The engine
// uses it to re-check the namespace quotas when such an event arrives,
// because the event lands on the controller and not on the quota.
func IsQuotaRefusal(note inventory.Note) bool {
	return slices.Contains(quotaRefusalReasons, note.Reason) &&
		(strings.Contains(note.Message, quotaRefusalText) ||
			strings.Contains(note.Message, quotaRejectText) ||
			strings.Contains(note.Message, claimWaitText))
}

// namesQuota reports whether a refusal names the quota, or any quota
// when the name is empty.
func namesQuota(message, quota string) bool {
	if quota == "" {
		return true
	}
	return strings.Contains(message, claimWaitText) ||
		strings.Contains(message, quotaRefusalText+quota+",") ||
		strings.Contains(message, quotaRejectText+quota+":")
}

// quotaRefusedCreate reports whether a controller in the namespace was
// recently refused a create because it would exceed a quota. A non-empty
// quota name narrows this to refusals that name that quota.
func quotaRefusedCreate(
	ctx detection.Context, namespace, quota string,
) bool {
	if ctx.Model == nil {
		return false
	}
	since := ctx.Now.Add(-EventWindow)
	for _, kind := range quotaCreators {
		for _, id := range ctx.Model.EntitiesIn(kind, namespace) {
			if stillRefused(ctx, id, quota) {
				return true
			}
			for _, note := range ctx.Model.Notes(id, since) {
				if IsQuotaRefusal(note) &&
					namesQuota(note.Message, quota) &&
					!admittedSince(ctx, id, note.At) {
					ctx.RecheckAfter(note.At.Add(EventWindow).
						Sub(ctx.Now) + time.Nanosecond)
					return true
				}
			}
		}
	}
	return false
}

// stillRefusedRecheck is how soon a refusal read from a condition is
// looked at again: the condition clears on the workload, not the quota.
const stillRefusedRecheck = time.Minute

// stillRefused reports a workload whose ReplicaFailure condition says now
// that the quota refuses its pods. The condition stays for as long as the
// refusal does; the events about it expire.
func stillRefused(
	ctx detection.Context, id inventory.EntityID, quota string,
) bool {
	e, ok := ctx.Model.Entity(id)
	key := kube.ConditionKey("ReplicaFailure")
	if !ok || text(e, key) != "True" {
		return false
	}
	note := inventory.Note{Reason: text(e, key+".reason"),
		Message: text(e, key+".message")}
	if !IsQuotaRefusal(note) || !namesQuota(note.Message, quota) {
		return false
	}
	ctx.RecheckAfter(stillRefusedRecheck)
	return true
}

// admittedSince reports whether a pod the refused controller owns was
// created after its last refusal: the retry was admitted, so the refusal
// is history and not why pods are missing.
func admittedSince(
	ctx detection.Context, controller inventory.EntityID, refused time.Time,
) bool {
	for _, pod := range kube.OwnedPods(ctx.Model, controller) {
		e, ok := ctx.Model.Entity(pod)
		if ok && timestamp(e, kube.AttrCreated).After(refused) {
			return true
		}
	}
	return false
}

// DefaultDetachStuck is how long a VolumeAttachment may take to detach;
// the attach-detach controller force-detaches after six minutes.
const DefaultDetachStuck = 10 * time.Minute

// DefaultDetachErrorGrace is how long a detach error may last before it
// is reported: the controller retries with back-off for minutes.
const DefaultDetachErrorGrace = 5 * time.Minute

// detachFailure reports a volume that cannot be detached: the CSI driver
// returned a detach error, or deletion of the attachment has been pending
// for DefaultDetachStuck. Until it detaches, the volume cannot attach to
// another node. When the node or the volume the attachment names no
// longer exists, nothing will ever finish the detach: the summary says so.
func detachFailure(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	message := text(e, kube.AttrDetachError)
	deleting := flag(e, kube.AttrDeleting)
	if message == "" && !deleting {
		return nil
	}
	since := valueSince(e, kube.AttrDetachError)
	if deleting {
		if at := deletingSince(e); !at.IsZero() {
			since = at
		}
	}
	if message == "" &&
		!sustained(ctx, "detach-stuck", since, DefaultDetachStuck) {
		return nil
	}
	// A detach error is retried: during a node's removal (spot, scale
	// down) the first attempts often fail and a later one succeeds. Only
	// an error that outlasts the retries is a failure.
	if message != "" && !deleting {
		since = ctx.Onset("detach-error", since)
		if !sustained(ctx, "detach-error", since, DefaultDetachErrorGrace) {
			return nil
		}
	}
	f := detection.Finding{
		Reason: reasons.VolumeDetachFailure, Severity: detection.Warning,
		Health: detection.Failing, Since: since,
		Summary: "Volume cannot be detached from its node",
	}
	if message != "" {
		f.Evidence = []detection.Evidence{
			{Label: detection.EvidenceDetachError, Value: message}}
	} else {
		f.Summary = "Volume has been detaching for " +
			format.Duration(ctx.Now.Sub(since))
	}
	if deleting {
		stuckDeleting(ctx, e, &f)
	}
	return []detection.Finding{f}
}

// deletingSince is when deletion of e was requested, or zero.
func deletingSince(e inventory.Entity) time.Time {
	since := timestamp(e, kube.AttrDeletingSince)
	if since.IsZero() {
		since = valueSince(e, kube.AttrDeleting)
	}
	return since
}

// stuckDeleting words a deleting attachment whose node or volume is gone.
// With the volume gone nothing can attach or detach it any more and no
// workload can ask for it, so the attachment is only housekeeping
// (Info), whether or not the node is gone too; with only the node gone
// the volume still cannot attach to another node, which stays a warning.
// The summary names the volume, the node and the driver: the
// attachment's own name is an opaque hash.
func stuckDeleting(
	ctx detection.Context, e inventory.Entity, f *detection.Finding,
) {
	node, nodeGone := goneRelated(ctx, e, inventory.RunsOn, kube.KindNode,
		kube.AttrAttachNode)
	pv, pvGone := goneRelated(ctx, e, inventory.References, kube.KindPV,
		kube.AttrAttachVolume)
	subject := "Attachment of volume " + pv + " to node " + node
	driver := text(e, kube.AttrAttacher)
	if driver != "" {
		subject += " by " + driver
	}
	var gone string
	switch {
	case nodeGone && pvGone:
		gone = "volume and node"
		f.Summary = subject + " is stuck deleting; its node and " +
			"volume no longer exist, so nothing is left to detach it"
	case pvGone:
		gone = "volume"
		f.Summary = subject + " is stuck deleting; the volume " + pv +
			" it attaches no longer exists"
	case nodeGone:
		gone = "node"
		f.Summary = subject + " is stuck deleting; its node no longer " +
			"exists"
	default:
		return
	}
	if pvGone {
		f.Severity = detection.Info
	}
	f.Evidence = append(f.Evidence,
		detection.Evidence{Label: detection.EvidenceAttachVolume, Value: pv},
		detection.Evidence{Label: detection.EvidenceAttachNode, Value: node},
		detection.Evidence{Label: detection.EvidenceAttachGone, Value: gone})
	if driver != "" {
		f.Evidence = append(f.Evidence, detection.Evidence{
			Label: detection.EvidenceAttachDriver, Value: driver})
	}
}

// goneRelated is the name of the object of kind that e names through
// rel, else through its attribute attr, and whether it is missing from
// the model. The attribute still names an object that was gone before
// kwatch started, when no relation to it is left. The name is empty
// when e names none.
func goneRelated(
	ctx detection.Context, e inventory.Entity, rel inventory.RelationType,
	kind inventory.Kind, attr string,
) (string, bool) {
	if ctx.Model == nil {
		return "", false
	}
	id := inventory.CoreID(kind, "", text(e, attr))
	for _, related := range ctx.Model.Related(e.ID, rel,
		inventory.Outgoing) {
		if related.Kind == kind {
			id = related
			break
		}
	}
	if id.Name == "" {
		return "", false
	}
	if !ctx.SyncedFor(kind) {
		// Wording only, so nothing is held back. Look again once the
		// kind has synced: nothing else touches the attachment to have
		// it worded then.
		ctx.RecheckAfter(unsyncedRecheck)
		return id.Name, false
	}
	return id.Name, !ctx.Model.Exists(id)
}

// unsyncedRecheck is how soon an attachment whose node or volume kind
// has not synced yet is looked at again.
const unsyncedRecheck = time.Minute
