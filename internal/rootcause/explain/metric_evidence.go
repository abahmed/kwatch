package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Metric evidence is read from the notes the metrics source recorded
// about an entity (kube.MetricEvidenceNote). The engine never queries a
// backend: a run without notes, whether no backend is configured or it
// did not answer, scores exactly as before. Only a signal that was
// measured can move a score; a missing one never lowers it.

// Weights of metric evidence. A saturated dependency raises a cause by
// more than a healthy one lowers it: metrics read from the dependency's
// own point of view can only say "busy", never "not the cause".
const (
	// MetricRaiseWeight corroborates a cause whose pods already fail.
	MetricRaiseWeight = 0.10
	// MetricSoleWeight is what saturation adds to a workload whose pods
	// all run and are ready. It offsets the coverage scorer's penalty
	// for a cause with no failing dependent (that penalty is no doubt
	// here: nothing fails there by definition), and a cap keeps the
	// score below high, since metrics alone are never certain.
	MetricSoleWeight = 0.25
	// MetricLowerWeight lowers a cause whose requests were served
	// normally.
	MetricLowerWeight = 0.08
)

// metricEvidenceOf is the metric evidence recorded about id.
func (v *view) metricEvidenceOf(id inventory.EntityID) []kube.MetricEvidence {
	return kube.MetricEvidenceOf(v.s.Model.Notes(id, time.Time{}))
}

// metricLead is how long before a failure the measure that explains it
// may have been taken last. An older one is about something that ended.
const metricLead = 15 * time.Minute

// metricEvidenceSince is the metric evidence about id that was still
// measured metricLead before effect began to fail, or later.
func (v *view) metricEvidenceSince(
	id, effect inventory.EntityID,
) []kube.MetricEvidence {
	all := v.metricEvidenceOf(id)
	if len(all) == 0 {
		return nil
	}
	start := v.failureStart(effect)
	var out []kube.MetricEvidence
	for _, ev := range all {
		if start.IsZero() || !ev.At.Before(start.Add(-metricLead)) {
			out = append(out, ev)
		}
	}
	return out
}

// failureStart is when effect began to fail. A start kwatch only
// noticed at its own start or a relist is when it looked, not when the
// failure began: the pod effect runs in keeps the time the cluster
// dated its failure (its readiness change), so the earlier of the two
// is taken. A container and its pod fail as one.
func (v *view) failureStart(effect inventory.EntityID) time.Time {
	start := v.startOf(effect)
	if !start.ok || !v.observedAtStart(start.t) {
		return start.t
	}
	if unit, ok := v.unitOf(effect); ok && unit != effect {
		if own := v.startOf(unit); own.ok {
			start = start.earlier(own.t)
		}
	}
	return start.t
}

// saturated reports whether any of the evidence is a saturated signal.
// A noisy signal, high before the incident too, never counts.
func saturated(evidence []kube.MetricEvidence) (kube.MetricEvidence, bool) {
	for _, ev := range evidence {
		if ev.State == kube.MetricSaturated {
			return ev, true
		}
	}
	return kube.MetricEvidence{}, false
}

// serviceHealthy reports a measurement of the requests the dependency
// serves (errors or latency) that stayed normal: the dependency
// answers its callers, so its pods failing is not what fails them.
func serviceHealthy(evidence []kube.MetricEvidence) bool {
	for _, ev := range evidence {
		serves := ev.Signal == kube.SignalErrors ||
			ev.Signal == kube.SignalLatency
		if serves && ev.State == kube.MetricNormal {
			return true
		}
	}
	return false
}
