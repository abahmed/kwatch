package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// schedulerVerdict is the most common reason the scheduler gave for
// not placing the pod, read from its findings' evidence. When no node
// meets the pod's node selector or affinity, that reason is the
// verdict: the scheduler names only the first check a node fails, so
// a tainted node that lacks the label counts under its taint.
func (v *view) schedulerVerdict(pod inventory.EntityID) (string, bool) {
	for _, f := range v.s.Findings[pod] {
		for _, e := range f.Evidence {
			if e.Label != "scheduler" {
				continue
			}
			blockers, _ := kube.ParseSchedulerMessage(e.Value)
			if len(blockers) == 0 {
				continue
			}
			if reason, ok := selectorVerdict(f, blockers); ok {
				return reason, true
			}
			return blockers[0].Reason, true
		}
	}
	return "", false
}

// selectorVerdict is the scheduler's selector reason when the finding
// says no node meets the pod's node selector or affinity.
func selectorVerdict(
	f detection.Finding, blockers []kube.Blocker,
) (string, bool) {
	if !slices.ContainsFunc(f.Evidence, func(e detection.Evidence) bool {
		return e.Label == detection.EvidenceFitSelector
	}) {
		return "", false
	}
	for _, b := range blockers {
		if kube.IsSelectorReason(b.Reason) {
			return b.Reason, true
		}
	}
	return "", false
}
