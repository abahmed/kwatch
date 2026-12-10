package detectors

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// daemonSetRollout reports a DaemonSet rolling update that moved no pod
// to the new template for DefaultRolloutStuck: the controller has not
// seen the latest spec, or some nodes keep the old pod because the new
// one never becomes ready. An OnDelete DaemonSet only rolls when people
// delete pods, so it is never stuck.
func daemonSetRollout(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	if text(e, kube.AttrUpdateStrategy) == "OnDelete" {
		return detection.Finding{}, false
	}
	desired, _ := number(e, kube.AttrDesiredReplicas)
	updated, known := number(e, kube.AttrUpdatedReplicas)
	if !known {
		return detection.Finding{}, false
	}
	generation, _ := number(e, kube.AttrGeneration)
	observed, _ := number(e, kube.AttrObservedGen)
	if desired == 0 || (updated >= desired && observed >= generation) {
		return detection.Finding{}, false
	}
	// A node joining raises desired before its pod exists; that wait
	// starts when desired changed, not when the rollout last moved.
	since := latest(latest(latest(
		valueSince(e, kube.AttrUpdatedReplicas),
		valueSince(e, kube.AttrObservedGen)),
		valueSince(e, kube.AttrGeneration)),
		valueSince(e, kube.AttrDesiredReplicas))
	if !sustained(ctx, "daemonset-rollout-stuck", since,
		DefaultRolloutStuck) {
		return detection.Finding{}, false
	}
	ready, _ := number(e, kube.AttrReadyReplicas)
	return detection.Finding{
		Reason: reasons.DaemonSetRolloutStuck, Severity: detection.Warning,
		Health: detection.Failing, Since: since,
		Summary: "Rollout is stuck: " + countText(updated) + " of " +
			countText(desired) + " pods updated",
		Evidence: append([]detection.Evidence{
			{Label: "updated replicas", Value: countText(updated)},
			{Label: "desired replicas", Value: countText(desired)},
			{Label: "ready replicas", Value: countText(ready)},
		}, daemonSetGaps(ctx.Model, e)...),
	}, true
}
