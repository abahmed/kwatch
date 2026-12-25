package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ModeBackendsSaturated is a workload behind a Service the effect calls
// whose pods all run and are ready, while the metrics backend shows a
// signal of the workload (errors, latency, CPU throttling, memory near
// its limit, connections near their maximum) saturated in the incident
// window and not before it. A finer mode names the Service like
// ModeBackendsFailing. Without that evidence there is no candidate: a
// ready backend is never blamed for being a dependency.
const ModeBackendsSaturated detection.Mode = "BackendsSaturated"

// backendSaturatedRow says that a workload saturated according to
// metrics explains the callers that fail on its Service. The prior is
// low: the verdict reads metrics, not a finding, so it reaches "likely"
// with the scorer's help and never "high" on its own.
var backendSaturatedRow = Row{
	Name: RuleCalledServiceBackendsSaturated,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeBackendsSaturated}},
	Link:   LinkBacks,
	Effect: Side{Kind: kube.KindPod, Modes: callerOrMount},
	// No less than the caller's log line gets (DependencyLogRow): the
	// line names the Service, the metric says what is wrong with it.
	Prior: 0.6,
}

func init() {
	registerEvidence(evidenceSource{name: "metrics", kind: AnyKind,
		link: LinkBacks, modes: metricsBackendModes})
}

// metricsBackendModes reads the metric evidence of the workload behind
// the Service the effect calls (evidenceSource).
func metricsBackendModes(
	v *view, id, effect inventory.EntityID,
) []modeHealth {
	call, ok := v.callOrWait(id, effect)
	if !ok {
		return nil
	}
	return v.saturatedBackendMode(id, effect, call.service,
		namedService(call.service))
}

// namedService is the finer mode that names the Service a call went to.
func namedService(service inventory.EntityID) detection.Mode {
	return detection.Mode("." + service.Namespace + "/" + service.Name)
}

// saturatedBackendMode is the pseudo mode of a workload behind service
// that has saturated metric evidence, when none of its pods fails: a
// failing pod is the backends-failing row's, and the metrics then only
// corroborate it (scoreMetrics).
func (v *view) saturatedBackendMode(
	id, effect, service inventory.EntityID, named detection.Mode,
) []modeHealth {
	if id.Kind == kube.KindPod {
		return nil
	}
	backends := v.selected(service)
	owns := false
	for _, pod := range rootcause.OwnedPods(v.s.Model, id) {
		v.gate(effect, pod)
		if backends[pod] {
			owns = true
		}
		if backends[pod] && v.unitFailing(pod) {
			return nil
		}
	}
	if _, ok := saturated(v.metricEvidenceSince(id, effect)); !owns || !ok {
		return nil
	}
	return pseudoFailing(ModeBackendsSaturated + named)
}

// calledRowNames are the rows that blame the workload behind a called
// Service; metric evidence about that workload speaks to them.
var calledRowNames = map[string]bool{
	RuleCalledServiceBackendsFailing:    true,
	RuleCalledServiceBackendAtZero:      true,
	"called-service-backends-not-ready": true,
	RuleCalledServiceBackendsSaturated:  true,
}

// backendsSaturated reports a Service one of whose workloads has saturated
// metric evidence when effect fails: the called-service rows show it, with
// structure and the metric, so the words of a log are left to them.
func (v *view) backendsSaturated(
	service, effect inventory.EntityID,
) bool {
	for _, owner := range v.ownersOfPods(service) {
		if _, ok := saturated(v.metricEvidenceSince(owner, effect)); ok {
			return true
		}
	}
	return false
}
