package compose

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection/reasons"
)

// This file says what the readiness check of a workload that never
// became ready got, from the kubelet's probe failure the workload's own
// finding keeps, in the words probeLead uses.

var (
	// probeStatus is a failed HTTP check, with any words that followed.
	probeStatus = regexp.MustCompile(
		`HTTP probe failed with statuscode: (\d{3})\s*(.*)$`)
	// probeAsked is the address a check that got no answer asked for.
	probeAsked = regexp.MustCompile(`Get "(https?://[^"]+)": (.*)$`)
)

// probeAnswerSentences say "Its readiness check answers HTTP 503." for a
// never-ready workload of an incident without a cause, unless a
// sentence already tells of the check.
func probeAnswerSentences(f caseFacts, told []sentence) []sentence {
	if !f.ok || f.p.Cause != nil || tellsOfReadiness(told) {
		return nil
	}
	for _, m := range failing(f.members) {
		if m.Reason != reasons.WorkloadNeverReady {
			continue
		}
		words := probeSaid(evidence(m, "readiness probe"))
		if words == "" {
			continue
		}
		return []sentence{{part: partProof, weight: weightError,
			reason: reasonWords, text: "Its readiness check" + words + "."}}
	}
	return nil
}

// lateProbeSentences add the check's answer to the update that says a
// workload never became healthy: the announcement may have left before
// the kubelet reported the probe.
func lateProbeSentences(f caseFacts, told []sentence) []sentence {
	neverHealthy := slices.ContainsFunc(told, func(s sentence) bool {
		return strings.Contains(s.text, "never become healthy")
	})
	if !neverHealthy {
		return nil
	}
	return probeAnswerSentences(f, told)
}

func tellsOfReadiness(told []sentence) bool {
	return slices.ContainsFunc(told, func(s sentence) bool {
		text := strings.ToLower(s.text)
		return strings.Contains(text, "readiness check") ||
			strings.Contains(text, "readiness probe")
	})
}

// probeSaid is the rest of a sentence about a probe failure, empty for
// a line of a shape kwatch does not read.
func probeSaid(line string) string {
	if m := probeStatus.FindStringSubmatch(line); m != nil {
		words := " answers HTTP " + m[1]
		if m[2] != "" {
			words += ": " + quoted(m[2])
		}
		return words
	}
	m := probeAsked.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	target := ""
	if u, err := url.Parse(m[1]); err == nil && u.Port() != "" {
		path := u.Path
		if path == "" {
			path = "/"
		}
		target = probeTarget("http " + path + " :" + u.Port())
	}
	switch {
	case strings.Contains(m[2], "deadline exceeded"),
		strings.Contains(m[2], "Timeout"):
		return target + " does not answer in time"
	case strings.Contains(m[2], "connection refused"):
		return target + " fails (connection refused)"
	}
	return ""
}
