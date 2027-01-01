package explain

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ruleCustomResourceFailing blames a custom resource's failing
// condition for what the resource owns.
const ruleCustomResourceFailing = "custom-resource-failing"

// crConditionModes are the failures of a custom resource's own
// condition: its controller's verdict on it.
var crConditionModes = []detection.Mode{
	detection.ModeCondition, detection.ModeNotReconciling}

// podSummaryWords are a custom resource's condition that reports the
// state of the pods it runs, in its own words for them: "2 of 2 brokers
// are not ready", "replicas unavailable".
var podSummaryWords = regexp.MustCompile(`(?i)` +
	`\b(?:pods?|replicas?|brokers?|members?|instances?)\b[^.;]{0,40}?` +
	`\bnot (?:ready|running|available)\b|` +
	`\b\d+ ?(?:of|/) ?\d+ (?:pods?|replicas?|brokers?|members?|` +
	`instances?)\b|` +
	`\b(?:pods?|replicas?|brokers?|members?|instances?) (?:are |is )?` +
	`(?:unavailable|crash\w*|failing|down)\b`)

// workloadWaitWords are a condition that says a workload is not ready,
// as an operator says when it waits for one it owns: "Exceeded timeout
// while waiting for StatefulSet resource events-kafka to be ready".
var workloadWaitWords = regexp.MustCompile(`(?i)` +
	`\b(?:statefulset|deployment|daemonset)s?\b[^.;]{0,80}?` +
	`(?:\bnot (?:yet )?(?:ready|available)\b|\bunavailable\b|` +
	`\bto (?:be|become) (?:ready|available)\b)`)

// crSummarizesPods reports a custom resource matched to what it owns
// when its condition only sums up its pods: the condition began after
// they failed, or its message speaks of their state (crReportsOwned).
// The pods failed for their own reason; the resource reports it. The
// row is Inside, so effectPredates does not time it.
func (v *view) crSummarizesPods(
	cr, effect inventory.EntityID, match rowMatch,
) bool {
	if match.row.Name != ruleCustomResourceFailing {
		return false
	}
	if v.crReportsOwned(cr) {
		return true
	}
	began := v.earliestSince([]inventory.EntityID{cr})
	failed := v.earliestSince(v.ownedUnits(effect))
	if !began.ok || !failed.ok || v.observedAtStart(began.t) ||
		v.observedAtStart(failed.t) {
		return false
	}
	return began.t.After(failed.t.Add(TemporalSlack))
}

// crReportsOwned reports a custom resource whose condition speaks of
// the state of what it owns: of its pods, in its own words for them, or
// of a workload it owns, by name, that is not ready.
func (v *view) crReportsOwned(cr inventory.EntityID) bool {
	text := v.errorText(cr)
	if podSummaryWords.MatchString(text) {
		return true
	}
	if !workloadWaitWords.MatchString(text) {
		return false
	}
	text = strings.ToLower(text)
	for _, id := range v.s.Model.Related(cr, inventory.OwnedBy,
		inventory.Incoming) {
		if slices.Contains(workloadKinds, id.Kind) &&
			strings.Contains(text, strings.ToLower(id.Name)) {
			return true
		}
	}
	return false
}

// crSummary reports a custom resource whose every failure is a
// condition that speaks of what it owns (crReportsOwned): it restates
// their failure, so what explains them explains it (addSummaries).
func (v *view) crSummary(id inventory.EntityID) bool {
	if id.Group == "" {
		return false
	}
	for _, f := range v.s.Findings[id] {
		if unhealthy(f) && !anyModeMatches(crConditionModes, f.Mode) {
			return false
		}
	}
	return v.crReportsOwned(id)
}

// ownedUnits are effect, its pod and containers, and for a workload its
// pods and their containers: where a failure of what a resource owns
// shows first.
func (v *view) ownedUnits(effect inventory.EntityID) []inventory.EntityID {
	pods := rootcause.OwnedPods(v.s.Model, effect)
	if pod, ok := v.podOf(effect); ok {
		pods = append(pods, pod)
	}
	out := []inventory.EntityID{effect}
	for _, pod := range pods {
		out = append(out, pod)
		out = append(out, v.s.Model.Related(pod, inventory.PartOf,
			inventory.Incoming)...)
	}
	return out
}
