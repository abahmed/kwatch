package scenarios

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var (
	afterChangeRe = regexp.MustCompile(`after the (\d\d:\d\d) UTC`)
	foundCountRe  = regexp.MustCompile(
		`found (\w+) (?:new )?(?:low-priority )?problems?\b`)
	opened = regexp.MustCompile(
		`\b(\w+) new low-priority problems?\b`)
	ongoing   = regexp.MustCompile(`\b(\w+) problems? still open\b`)
	affecting = regexp.MustCompile(`affecting (\w+) workloads?\b`)
)

// checkCauseBacked is I2: a cause the message states must rest on the
// incident's cause record, and a confident one on evidence.
func checkCauseBacked(m invMsg) []invViolation {
	if !m.hasIncident() {
		return nil
	}
	c := m.Dec.Incident.Cause
	var out []invViolation
	stated := invStatesCause(m, m.own())
	switch {
	case stated && (c == nil || c.Rule == "" || c.Root.Name == ""):
		out = append(out, invViolation{"I2.cause-without-record",
			"states a cause but the incident has no cause record " +
				"naming a rule and a root"})
	case m.Msg.Confidence != "" && len(c.Proof) == 0 &&
		len(c.RootFindings) == 0 && c.Change == nil &&
		len(m.Dec.Facts.Evidence) == 0:
		out = append(out, invViolation{"I2.cause-without-evidence",
			"cause rule " + c.Rule + " is stated at " + m.Msg.Confidence +
				" with no proof, root finding, change or fact"})
	}
	return out
}

// checkNoPrediction is I4. It reuses the scanner the golden test uses
// (no_prediction_test.go), so the two cannot disagree on a word.
func checkNoPrediction(m invMsg) []invViolation {
	var out []invViolation
	for _, text := range []string{m.Msg.Note, m.Msg.Short} {
		for _, hit := range predictionHits(text) {
			out = append(out, invViolation{"I4.prediction", hit})
		}
	}
	return out
}

// checkCountsAndTimes is I5: numbers and times in the text must equal
// the structured fields they are read from.
func checkCountsAndTimes(m invMsg) []invViolation {
	own := m.own()
	out := changeTimeMatches(m, own)
	out = append(out, listedCounts(m, own)...)
	return append(out, impactCount(m, own)...)
}

// changeTimeMatches: "after the 10:03 UTC change" is the blamed change.
func changeTimeMatches(m invMsg, own string) []invViolation {
	c := m.Dec.Incident.Cause
	got := afterChangeRe.FindStringSubmatch(own)
	if !m.hasIncident() || got == nil || c == nil || c.Change == nil {
		return nil
	}
	if want := c.Change.At.UTC().Format("15:04"); got[1] != want {
		return []invViolation{{"I5.change-time",
			"says " + got[1] + " UTC, the blamed change is at " + want}}
	}
	return nil
}

// listedCounts: a roll-up names as many problems as it has members, a
// digest as many as it lists.
func listedCounts(m invMsg, own string) []invViolation {
	var out []invViolation
	if got := foundCountRe.FindStringSubmatch(own); got != nil &&
		len(m.Msg.Members) > 0 {
		out = append(out, countDiff("I5.rollup-count", got[1],
			len(m.Msg.Members))...)
	}
	if l := m.Msg.Listed; l != nil {
		if got := opened.FindStringSubmatch(own); got != nil {
			out = append(out, countDiff("I5.digest-opened-count", got[1],
				l.Opened)...)
		}
		if got := ongoing.FindStringSubmatch(own); got != nil {
			out = append(out, countDiff("I5.digest-ongoing-count", got[1],
				l.Ongoing)...)
		}
	}
	return out
}

func countDiff(rule, word string, want int) []invViolation {
	n, ok := number(word)
	if !ok || n == want {
		return nil
	}
	return []invViolation{{rule, "text says " + word + ", data holds " +
		strconv.Itoa(want)}}
}

var workloadKinds = map[inventory.Kind]bool{
	kube.KindDeployment: true, kube.KindStatefulSet: true,
	kube.KindDaemonSet: true,
}

// impactCount: "affecting three workloads" counts the impact list.
func impactCount(m invMsg, own string) []invViolation {
	got := affecting.FindStringSubmatch(own)
	if !m.hasIncident() || got == nil {
		return nil
	}
	n := 0
	for _, e := range m.Dec.Incident.Impact {
		if workloadKinds[e.Kind] {
			n++
		}
	}
	if strings.EqualFold(got[1], "one") && n == 0 {
		return nil
	}
	return countDiff("I5.impact-count", got[1], n)
}
