package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// unexplainedRoot is where a failure without a cause belongs: its own
// workload. A
// Service left without backends because the pods of its one workload fail
// is part of that failure, whatever breaks them, and not a second one.
func (a *areaPlacer) unexplainedRoot(
	failure inventory.EntityID,
) inventory.EntityID {
	if failure.Kind == kube.KindService && a.noBackends(failure) {
		w := selectedWorkload(a.s.Model, failure)
		if w.Name != "" && a.failing(w) {
			return w
		}
	}
	return defaultRoot(a.s.Model, failure)
}

// noBackends reports a Service that fails for having no ready backend.
func (a *areaPlacer) noBackends(service inventory.EntityID) bool {
	for _, f := range a.s.Findings[service] {
		if f.Mode.Within(detection.ModeNoEndpoints) {
			return true
		}
	}
	return false
}

// failing reports a workload one of whose pods fails by more than not
// being ready, which only says what the Service says.
func (a *areaPlacer) failing(workload inventory.EntityID) bool {
	for id, findings := range a.s.Findings {
		if !slices.ContainsFunc(findings, moreThanUnready) {
			continue
		}
		pod, ok := rootcause.PodOf(a.s.Model, id)
		if ok && rootcause.TopOwner(a.s.Model, pod) == workload {
			return true
		}
	}
	return false
}

func moreThanUnready(f detection.Finding) bool {
	return !f.Mode.Within(detection.ModeNotReady)
}
