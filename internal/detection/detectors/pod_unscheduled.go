package detectors

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// unscheduledSummary says what a pod without a scheduling condition
// waits for; the time it has waited follows. Once the scheduler chose a
// node it writes the condition only after the pod's volumes are ready.
func unscheduledSummary(ctx detection.Context, e inventory.Entity) string {
	switch {
	case kube.NodeChosen(e) == "":
		return "Pod has not been looked at by the scheduler for "
	case waitsForVolume(ctx, e):
		return "Pod has a node but has been waiting for its volume for "
	}
	return "Pod has not been placed on the node the scheduler chose for "
}

// waitsForVolume reports a pod that mounts a claim without a volume.
func waitsForVolume(ctx detection.Context, pod inventory.Entity) bool {
	if ctx.Model == nil {
		return false
	}
	for _, id := range ctx.Model.Related(
		pod.ID, inventory.Mounts, inventory.Outgoing,
	) {
		claim, ok := ctx.Model.Entity(id)
		if ok && claim.ID.Kind == kube.KindPVC &&
			text(claim, kube.AttrPhase) == "Pending" {
			return true
		}
	}
	return false
}
