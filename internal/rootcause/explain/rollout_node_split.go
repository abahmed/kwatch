package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// nodeAllocationRow lets a node short of memory explain a container
// that keeps crashing because it could not allocate memory there: the
// process asked the kernel for memory the node did not have.
var nodeAllocationRow = Row{
	Name: RuleNodeMemoryPressure,
	Cause: Side{Kind: kube.KindNode,
		Modes: []detection.Mode{
			detection.ModeMemoryPressure, detection.ModeMemory}},
	Link: LinkRunsOn,
	Effect: Side{Kind: kube.KindPod, Signal: SignalAllocation,
		Modes: []detection.Mode{detection.ModeCrashLoop,
			detection.ModeRestarting, detection.ModeError,
			detection.ModeExit}},
	Prior: 0.7,
}

// revisionRunsElsewhere reports a rollout every pod of which that it
// explains runs on a failing node while a pod of the same revision runs
// on another node: the template starts there, so where the failing pods
// run is the difference, not what the release changed.
func (v *view) revisionRunsElsewhere(c *candidate) bool {
	split := false
	for _, effect := range c.direct() {
		if effect.Kind != kube.KindPod && effect.Kind != kube.KindContainer {
			continue
		}
		pod, ok := v.podOf(effect)
		if !ok {
			return false
		}
		node, ok := v.nodeOf(pod)
		if !ok || !v.failing(node) || !v.splitOnNode(effect, node) {
			return false
		}
		split = true
	}
	return split
}

// rolloutPreviousFails reports a rollout whose latest template edit
// left a failing pod of an earlier revision (previousFails): the
// release cannot have broken that pod.
func (v *view) rolloutPreviousFails(c *candidate) bool {
	var latest inventory.Change
	for _, change := range v.changesOf(c.id) {
		if changeMode(change) == ModeSpecChanged &&
			change.At.After(latest.At) {
			latest = change
		}
	}
	return !latest.At.IsZero() && v.s.previousFails(latest, c.direct())
}
