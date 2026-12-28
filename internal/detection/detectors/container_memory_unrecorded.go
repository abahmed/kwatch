package detectors

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/judge"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// peakRecheck is how soon a killed container is looked at again: its
// pod's peak is read apart from the container's own state.
const peakRecheck = 30 * time.Second

// withUnrecordedMemoryKill names a kill by the memory limit that the
// runtime recorded as a bare exit code 137, which it often does for a
// container that lives only a moment. The kernel's own peak for the pod
// says it: this container alone took the pod to the limit.
func withUnrecordedMemoryKill(
	ctx detection.Context, e inventory.Entity, found []detection.Finding,
) []detection.Finding {
	peak, ok := peakAtLimit(ctx, e)
	if !ok {
		if judge.HasMemoryLimit(e) {
			ctx.RecheckAfter(peakRecheck)
		}
		return found
	}
	for i := range found {
		if !slices.Contains(killedReasons, found[i].Reason) {
			continue
		}
		ctx.Onset(memoryKillKey, time.Time{})
		found[i].Reason = reasons.OOMKilled
		found[i].Summary = containerRole(e) + " was killed for " +
			"exceeding its memory limit"
		found[i].Evidence = append(append(found[i].Evidence,
			detection.Evidence{Label: detection.EvidencePodMemoryPeak,
				Value: quantity(peak)}), memoryEvidence(e)...)
	}
	return found
}

// peakAtLimit is the pod's memory peak when it reached the memory limit
// of e and can only be e's: no other container of the pod has run. A
// container the kubelet evicted or lost track of was not killed by its
// limit.
func peakAtLimit(
	ctx detection.Context, e inventory.Entity,
) (float64, bool) {
	limit, limited := judge.MemoryLimit(e)
	pod, ok := owningPod(ctx, e)
	if !limited || !ok || text(pod, kube.AttrReason) == reasons.Evicted ||
		text(e, kube.AttrStateReason) == containerStatusUnknown ||
		text(e, kube.AttrLastReason) == containerStatusUnknown {
		return 0, false
	}
	peak, ok := number(pod, kube.AttrPodMemoryPeak)
	if !ok || peak < limit || !onlyOneRan(ctx, pod.ID, e.ID) {
		return 0, false
	}
	return peak, true
}

// onlyOneRan reports that no container of the pod but this one has run.
func onlyOneRan(
	ctx detection.Context, pod, container inventory.EntityID,
) bool {
	for _, id := range ctx.Model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		if id == container || id.Kind != kube.KindContainer {
			continue
		}
		other, ok := ctx.Model.Entity(id)
		if !ok {
			continue
		}
		restarts, _ := number(other, kube.AttrRestarts)
		if text(other, kube.AttrState) != "waiting" || restarts > 0 ||
			text(other, kube.AttrLastReason) != "" {
			return false
		}
	}
	return true
}
