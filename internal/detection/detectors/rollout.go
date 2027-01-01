package detectors

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// DefaultRolloutStuck is how long a StatefulSet rollout may make no
// progress. It replaces one pod at a time and waits for each to be ready.
const DefaultRolloutStuck = 10 * time.Minute

// statefulSetRollout reports a StatefulSet whose update revision has not
// replaced its current revision: a partition holding ordinals back, or
// updated pods that stopped progressing (usually one ordinal that never
// becomes ready). OnDelete StatefulSets only roll when pods are deleted.
func statefulSetRollout(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	update := text(e, kube.AttrRevision)
	current := text(e, kube.AttrCurrentRevision)
	if update == "" || current == "" || update == current ||
		text(e, kube.AttrUpdateStrategy) == "OnDelete" {
		return detection.Finding{}, false
	}
	desired, _ := number(e, kube.AttrReplicas)
	updated, _ := number(e, kube.AttrUpdatedReplicas)
	partition, _ := number(e, kube.AttrPartition)
	evidence := rolloutEvidence(e, updated, partition)
	if partition > 0 && updated >= desired-partition {
		return heldByPartition(ctx, e, current, partition, evidence)
	}
	since := latest(valueSince(e, kube.AttrRevision),
		valueSince(e, kube.AttrUpdatedReplicas))
	if !heldByTerminatingPod(ctx, e.ID) && !sustained(ctx,
		"rollout-stuck", statefulSetMoved(ctx, e), DefaultRolloutStuck) {
		return detection.Finding{}, false
	}
	summary := "Rollout to revision " + update + " is stuck: " +
		countText(updated) + " of " + countText(desired) + " pods updated"
	if blocked := unreadyPods(ctx, e.ID); len(blocked) > 0 {
		summary += "; " + strings.Join(blocked, ", ") + " not ready"
		for _, name := range blocked {
			evidence = append(evidence,
				detection.Evidence{Label: "not ready", Value: name})
		}
	}
	return detection.Finding{
		Reason: reasons.StatefulSetRolloutStuck, Severity: detection.Warning,
		Health: detection.Failing, Since: since, Summary: summary,
		Evidence: evidence,
	}, true
}

// heldByPartition handles a rollout that stops at a partition. Setting a
// partition is how a canary or staged rollout is done on purpose, so it is
// not a finding by itself. It becomes one when pods of the StatefulSet are
// failing, because then the held rollout may be the reason.
func heldByPartition(
	ctx detection.Context, e inventory.Entity, current string,
	partition float64, evidence []detection.Evidence,
) (detection.Finding, bool) {
	blocked := unreadyPods(ctx, e.ID)
	if len(blocked) == 0 {
		return detection.Finding{}, false
	}
	for _, name := range blocked {
		evidence = append(evidence,
			detection.Evidence{Label: "not ready", Value: name})
	}
	return detection.Finding{
		Reason: reasons.StatefulSetRolloutStuck, Severity: detection.Warning,
		Health: detection.Failing,
		Since:  valueSince(e, kube.AttrPartition),
		Summary: "Rollout is held by partition " + countText(partition) +
			" and " + strings.Join(blocked, ", ") + " not ready: " +
			"ordinals below it keep revision " + current,
		Evidence: evidence,
	}, true
}

func rolloutEvidence(
	e inventory.Entity, updated, partition float64,
) []detection.Evidence {
	current, _ := number(e, kube.AttrCurrentReplicas)
	return []detection.Evidence{
		{Label: "current revision", Value: text(e, kube.AttrCurrentRevision)},
		{Label: "update revision", Value: text(e, kube.AttrRevision)},
		{Label: "current replicas", Value: countText(current)},
		{Label: "updated replicas", Value: countText(updated)},
		{Label: "partition", Value: countText(partition)},
	}
}

// heldByTerminatingPod reports a pod of the owner that has been
// terminating for longer than a rollout may stall: the StatefulSet waits
// for it before it replaces the next ordinal, so the stall has already
// lasted as long as the pod has been stuck.
func heldByTerminatingPod(
	ctx detection.Context, owner inventory.EntityID,
) bool {
	if ctx.Model == nil {
		return false
	}
	for _, id := range ctx.Model.Related(
		owner, inventory.OwnedBy, inventory.Incoming,
	) {
		pod, ok := ctx.Model.Entity(id)
		if !ok || id.Kind != kube.KindPod || !flag(pod, kube.AttrDeleting) {
			continue
		}
		if _, deadline := deletionTimes(pod); !deadline.IsZero() &&
			ctx.Now.Sub(deadline) >= DefaultRolloutStuck {
			return true
		}
	}
	return false
}

// unreadyPods names the owned pods that are not ready, in name order.
func unreadyPods(
	ctx detection.Context, owner inventory.EntityID,
) []string {
	if ctx.Model == nil {
		return nil
	}
	var out []string
	for _, id := range ctx.Model.Related(
		owner, inventory.OwnedBy, inventory.Incoming,
	) {
		pod, ok := ctx.Model.Entity(id)
		if ok && id.Kind == kube.KindPod && !flag(pod, kube.AttrReady) {
			out = append(out, id.Name)
		}
	}
	sort.Strings(out)
	return out
}

func countText(value float64) string {
	return strconv.Itoa(int(value))
}
