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
	start := v.startOf(effect).t
	var out []kube.MetricEvidence
	for _, ev := range v.metricEvidenceOf(id) {
		if start.IsZero() || !ev.At.Before(start.Add(-metricLead)) {
			out = append(out, ev)
		}
	}
	return out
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
