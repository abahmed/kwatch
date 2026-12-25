package explain

import (
	"fmt"
	"math"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ProofSaturated says a metric of the cause was saturated in the
// incident window and not before it; Count is the peak in whole percent
// when the signal is a ratio (metrics).
const ProofSaturated rootcause.ProofCode = "saturated"

// ProofServedNormally says the requests the cause serves stayed normal
// in the incident window (metrics).
const ProofServedNormally rootcause.ProofCode = "served-normally"

func init() {
	// After the counterfactual checks: metrics only move what the
	// structure of the cluster already proposed.
	scorers = append(scorers, scorer{"metrics", scoreMetrics})
}

// scoreMetrics moves the confidence of a workload blamed for the
// callers of its Service by what the metrics backend measured about it.
// A saturated signal raises it, never to high on its own: the lift is
// capped, as a cause read from a log line is. Requests served normally
// lower it. A workload without metric evidence, and a noisy signal that
// was high before the incident too, say nothing.
func scoreMetrics(v *view, c *candidate) outcome {
	if !coversCalledService(c) {
		return outcome{}
	}
	var evidence []kube.MetricEvidence
	for _, effect := range c.direct() {
		if evidence = v.metricEvidenceSince(c.id, effect); evidence != nil {
			break
		}
	}
	if ev, ok := saturated(evidence); ok && !v.policyInDoubt(c) {
		return outcome{weight: raiseWeight(c), code: ProofSaturated,
			capped: true, count: int(math.Round(ev.Peak * 100)),
			text: fmt.Sprintf("its %s was saturated in the incident "+
				"window (peak %s, before %s)", ev.Signal,
				metricText(ev.Peak), metricText(ev.Base))}
	}
	if serviceHealthy(evidence) {
		return outcome{weight: -MetricLowerWeight,
			code: ProofServedNormally,
			text: "its requests were served normally in the incident " +
				"window"}
	}
	return outcome{}
}

// raiseWeight is the sole weight of the saturated row and the
// corroborating weight of the rows that blame pods already failing.
func raiseWeight(c *candidate) float64 {
	for _, effect := range c.direct() {
		if c.covers[effect].match.row.Name ==
			RuleCalledServiceBackendsSaturated {
			return MetricSoleWeight
		}
	}
	return MetricRaiseWeight
}

// policyInDoubt reports a candidate whose callers may have been cut by
// a policy kwatch cannot read or missed the change of: saturation is
// never put above that doubt (hidden_missed_change.go).
func (v *view) policyInDoubt(c *candidate) bool {
	for _, effect := range c.direct() {
		if len(v.policyDoubt(effect)) > 0 {
			return true
		}
	}
	return false
}

// coversCalledService reports a candidate that explains callers through
// a row that blames the workload behind their Service.
func coversCalledService(c *candidate) bool {
	for _, effect := range c.direct() {
		if calledRowNames[c.covers[effect].match.row.Name] {
			return true
		}
	}
	return false
}

func metricText(v float64) string { return fmt.Sprintf("%.2g", v) }
