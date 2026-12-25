package detectors

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
)

// evictedClean reports a pod the kubelet evicted whose program ended
// with exit code 0 when it was told to stop. Kubernetes then writes the
// phase Succeeded and no reason, so the pod reads as finished work while
// its controller starts the next one into the same limit. Only the
// Evicted event says what happened.
func evictedClean(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if ctx.Model == nil {
		return nil
	}
	since := podFailedAt(ctx, e)
	for _, note := range ctx.Model.Notes(e.ID, ctx.Now.Add(-EventWindow)) {
		if !note.Warning || note.Reason != reasons.Evicted {
			continue
		}
		if evictionOver(ctx, since) {
			return nil
		}
		return []detection.Finding{{
			Reason: reasons.Evicted, Severity: failedPodSeverity(ctx, since),
			Since: since, Summary: "Pod was evicted",
			Evidence: []detection.Evidence{{
				Label: "message", Value: note.Message}},
		}}
	}
	return nil
}
