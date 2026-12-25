package detectors

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// pullingImage reports a pod whose only wait left is for its images: its
// volumes are mounted and its network is up (the kubelet then sets
// PodReadyToStartContainers), no container has started and none reports a
// problem. The kubelet pulls one image at a time by default, so a pod may
// also be waiting behind another pod's image.
func pullingImage(ctx detection.Context, pod inventory.Entity) bool {
	ready, _, _ := condition(pod, "PodReadyToStartContainers")
	if ready != "True" || ctx.Model == nil {
		return false
	}
	waiting := false
	for _, id := range ctx.Model.Related(pod.ID, inventory.PartOf,
		inventory.Incoming) {
		c, ok := ctx.Model.Entity(id)
		if !ok || flag(c, kube.AttrInit) {
			continue
		}
		if text(c, kube.AttrStateReason) != reasons.ContainerCreating {
			return false
		}
		waiting = true
	}
	return waiting
}
