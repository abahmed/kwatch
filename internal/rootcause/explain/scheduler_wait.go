package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// LinkAwaitsScheduler links a pod no scheduler has looked at to the
// scheduler. Such a pod has no node and no scheduling condition: a
// running scheduler writes one or the other, so a single pod is enough
// where the scheduler's Lease is also not renewed.
const LinkAwaitsScheduler LinkType = "awaits-scheduler"

var schedulerWaitRow = Row{
	Name: "scheduler-unavailable",
	Cause: Side{Kind: kindScheduler,
		Modes: []detection.Mode{detection.ModeUnavailable}},
	Link:   LinkAwaitsScheduler,
	Effect: podSide(detection.ModePending),
	Prior:  0.85,
}

// neverScheduled reports a pod that waits for the default scheduler and
// that none has looked at. The Lease says nothing of another scheduler.
func (v *view) neverScheduled(id inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(id)
	if !ok || id.Kind != kube.KindPod {
		return false
	}
	return attrText(e, kube.ConditionKey("PodScheduled")) == "" &&
		kube.NodeChosen(e) == "" &&
		attrText(e, kube.AttrOtherScheduler) == "" &&
		len(v.s.Model.Related(id, inventory.RunsOn,
			inventory.Outgoing)) == 0
}
