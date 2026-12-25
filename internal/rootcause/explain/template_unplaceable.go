package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection/detectors"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// templateUnplaceable reports a pod whose own template cannot be placed
// whatever the cluster holds.
func (v *view) templateUnplaceable(pod inventory.EntityID) bool {
	for _, f := range v.s.Findings[pod] {
		for _, e := range f.Evidence {
			if e.Label == detectors.LabelExceedsNodes {
				return true
			}
			if hasSignal(SignalSpread, e.Value) {
				return true
			}
		}
	}
	for _, note := range v.s.Model.Notes(pod, v.since) {
		if strings.Contains(strings.ToLower(note.Message),
			"pod anti-affinity rules") {
			return pod.Kind == kube.KindPod
		}
	}
	return false
}

// releasedLately reports a pod of a release: its owner changed in the
// window, or it is of the newest revision while the one before serves.
// The second still shows a stalled release after a restart of kwatch.
func (v *view) releasedLately(pod inventory.EntityID) bool {
	if v.ownerChanged(pod) {
		return true
	}
	deployment, ok := deploymentOf(v.s.Model, pod)
	if !ok {
		return false
	}
	newest, ok := v.s.newestReplicaSet(deployment)
	return ok && directlyOwned(v.s.Model, pod, newest) &&
		v.s.previousHealthy(deployment)
}
