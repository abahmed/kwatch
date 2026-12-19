package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
)

// withMembers rewrites every member of the incident with edit.
func withMembers(
	p incident.Incident, edit func(*detection.Finding),
) incident.Incident {
	for k, m := range p.Members {
		edit(&m)
		p.Members[k] = m
	}
	return p
}

// A liveness kill leads the message: no "Cause not found yet" after
// it, while a plain crash keeps the sentence.
func TestKnownLivenessKillDropsCauseNotFound(t *testing.T) {
	killed := withMembers(unclearIncident(false),
		func(m *detection.Finding) {
			m.Reason = reasons.LivenessKilled
			m.Mode = detection.ModeCrashLoopLiveness
			m.Summary = "Container keeps failing its liveness check " +
				"(HTTP 500), so the kubelet keeps restarting it"
		})
	text := checkedText(killed)
	assert.Contains(t, text, "so the kubelet keeps restarting it.")
	assert.NotContains(t, text, "Cause not found yet", text)
	assert.Contains(t, checkedText(unclearIncident(false)),
		"Cause not found yet")
}

// Pods held by a readiness gate are told so after the lead, in place
// of "Cause not found yet".
func TestReadinessGateLeadsInPlaceOfCauseNotFound(t *testing.T) {
	gated := withMembers(unclearIncident(false),
		func(m *detection.Finding) {
			m.Reason = reasons.ContainersNotReady
			m.Mode = detection.ModeNotReady
			m.Summary = "Pod has not been ready for 3m"
			m.Evidence = []detection.Evidence{{
				Label: detection.EvidenceReadinessGate,
				Value: "lb.example/ready=Missing"}}
		})
	text := checkedText(gated)
	assert.NotContains(t, text, "Cause not found yet", text)
	assert.Contains(t, text, "One pod is not ready and its readiness "+
		"gate lb.example/ready is not seen True: a pod is not ready "+
		"until every readiness gate is True.", text)
}

func TestUnmetGatesCountsPodsAndWordsEachGateOnce(t *testing.T) {
	gate := func(value string) detection.Evidence {
		return detection.Evidence{Label: detection.EvidenceReadinessGate,
			Value: value}
	}
	gates, pods := unmetGates([]detection.Finding{
		{Evidence: []detection.Evidence{gate("b.io/x=Missing"),
			gate("a=False (Draining)")}},
		{Evidence: []detection.Evidence{gate("b.io/x=Missing")}},
		{Evidence: []detection.Evidence{{Label: "other", Value: "v"}}},
	})
	assert.Equal(t, []string{"a (False, Draining)", "b.io/x"}, gates)
	assert.Equal(t, 2, pods)
	assert.Equal(t, "a (False)", gateWords("a=False"))

	f := caseFacts{members: []detection.Finding{
		{Evidence: []detection.Evidence{gate("a=False"), gate("b=False")}},
		{Evidence: []detection.Evidence{gate("a=False")}},
	}}
	got := gateSentences(f)
	if assert.Len(t, got, 1) {
		assert.True(t, strings.HasPrefix(got[0].text, "Two pods are not "+
			"ready and their readiness gates a (False) and b (False) "+
			"are not seen True"), got[0].text)
	}
	assert.Empty(t, gateSentences(caseFacts{}))
}
