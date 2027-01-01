package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
)

// weightBaseline ranks the comparison with the workload's own past: it
// is what tells a reader whether the failure is news, so it sits above
// the memory history.
const weightBaseline = 0.7

// baselineSentences compare a finding with what its workload did over
// the last week, from the evidence the detectors attached. They only
// describe the past: "restarts 12×/h vs a usual 0.1×/h". Each figure
// keeps the verdict of the finding it came from, and a verdict says
// each metric once, by the first finding with it.
func baselineSentences(f caseFacts) []sentence {
	var out []sentence
	for i, verdict := range []detection.Normality{detection.NormalUnusual,
		detection.NormalUsual, detection.NormalUnjudged} {
		var phrases []string
		said := map[string]bool{}
		for _, m := range f.members {
			for _, e := range m.Evidence {
				metric := baselineMetric(e.Value)
				if m.Normal != verdict ||
					e.Label != detection.EvidenceBaseline || said[metric] {
					continue
				}
				said[metric] = true
				phrases = append(phrases, baselinePhrase(e.Value))
			}
		}
		if len(phrases) > 0 {
			out = append(out, sentence{part: partProof,
				weight: weightBaseline - float64(i)/100,
				text: baselineLead[verdict] + strings.Join(phrases, "; ") +
					"."})
		}
	}
	return out
}

// baselineMetric is what a baseline phrase measures: the words before
// its first figure ("restarts" in "restarts 8×/h vs a usual 2×/h").
func baselineMetric(phrase string) string {
	if i := strings.IndexAny(phrase, "0123456789"); i >= 0 {
		return strings.TrimSpace(phrase[:i])
	}
	return phrase
}

// oneRestart starts the phrase of a workload that restarted once in
// the last hour: "restarts 1×/h, usually none". One restart is no rate.
const oneRestart = "restarts 1×/h"

// baselinePhrase words a baseline figure for a reader. One restart in
// the last hour reads "restarted once in the last hour, usually never"
// or "..., against a usual 0.08×/h"; any other figure is kept.
func baselinePhrase(phrase string) string {
	rest, ok := strings.CutPrefix(phrase, oneRestart)
	switch {
	case !ok:
		return phrase
	case rest == ", usually none":
		return "restarted once in the last hour, usually never"
	}
	if usual, ok := strings.CutPrefix(rest, " vs "); ok {
		return "restarted once in the last hour, against " + usual
	}
	return phrase
}

// baselineLead introduces the figures of one verdict.
var baselineLead = map[detection.Normality]string{
	detection.NormalUnusual:  "That is unusual for this workload: ",
	detection.NormalUsual:    usualLead,
	detection.NormalUnjudged: "Over the last week of this workload: ",
}

const usualLead = "That is within what this workload normally does: "

// usualTail is what a list line adds for an incident the workload's
// normal excused: "(within its normal: restarts 2×/h vs a usual 2×/h)".
// It is empty for any other incident.
func usualTail(d incident.Decision) string {
	for _, m := range sortedMembers(d.Incident) {
		if m.Normal != detection.NormalUsual {
			continue
		}
		for _, e := range m.Evidence {
			if e.Label == detection.EvidenceBaseline {
				return " (within its normal: " + baselinePhrase(e.Value) +
					")"
			}
		}
	}
	return ""
}

// withUsualTail puts the tail before the full stop of a sentence title.
func withUsualTail(title string, d incident.Decision) string {
	tail := usualTail(d)
	if tail == "" {
		return title
	}
	return strings.TrimSuffix(title, ".") + tail + "."
}
