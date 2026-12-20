package dashboard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// pagedTwice is a page-tier issue that paged three times (two earlier
// occurrences and the current one, which cleared after a minute), each
// clearing after lasted.
func pagedTwice(id string, lasted time.Duration) incident.Incident {
	p := noisyIssue(id, incident.Page,
		noisyOcc(30*time.Hour, lasted, true),
		noisyOcc(20*time.Hour, lasted, true))
	p.Resolved = p.Opened.Add(lasted)
	return p
}

func TestNoisyPagedSelfClearedWithOneWorkloadOffersNoSetting(t *testing.T) {
	got := noisyOf(pagedTwice("a", 5*time.Minute))

	require.Len(t, got, 1)
	assert.Equal(t, NoisyPagedSelfCleared, got[0].Kind)
	assert.Equal(t, 3, got[0].Messages)
	assert.Equal(t, "Paged 3 times in the last 7 days; every one "+
		"cleared on its own within 10 minutes, with no change by a "+
		"person and no lost traffic.", got[0].Evidence)
	assert.Contains(t, got[0].Advice, "Fix this workload first.")
	assert.Empty(t, got[0].Setting)
	assert.NotContains(t, got[0].Advice, "silence rule")
}

func TestNoisyPagedSelfClearedOnTwoWorkloadsOffersTheReasonSetting(
	t *testing.T,
) {
	got := noisyOf(pagedTwice("a", 5*time.Minute),
		pagedTwice("b", 5*time.Minute))

	require.Len(t, got, 2)
	assert.Equal(t, "severityByReason:\n  OOMKilled: high\n",
		got[0].Setting)
	assert.Contains(t, got[0].Advice, "noisy on 2 workloads")
	assert.Contains(t, got[0].Advice, "Fix this workload first.")
}

func TestNoisyOtherReasonsDoNotMakeItWide(t *testing.T) {
	other := pagedTwice("b", 5*time.Minute)
	other.Members = map[detection.Key]detection.Finding{
		{Entity: other.Root, Reason: "Evicted"}: {Entity: other.Root,
			Reason: "Evicted"}}

	got := noisyOf(pagedTwice("a", 5*time.Minute), other)

	require.Len(t, got, 2)
	assert.Empty(t, got[0].Setting)
	assert.Empty(t, got[1].Setting)
}

func TestNoisyAcknowledgementAloneIsNotEnough(t *testing.T) {
	// Pages that did not clear by themselves stay recurring whether or
	// not anybody acknowledged them.
	for _, acked := range []bool{false, true} {
		p := pagedTwice("a", 40*time.Minute)
		if acked {
			p.Ack = &incident.Ack{Note: "on it"}
		}
		got := noisyOf(p, pagedTwice("b", 40*time.Minute))
		require.Len(t, got, 2)
		assert.Equal(t, NoisyRecurring, got[0].Kind)
		assert.Empty(t, got[0].Setting)
		assert.Contains(t, got[0].Advice, "no setting")
	}
}

func TestNoisyAcknowledgementIsOnlyExtraEvidence(t *testing.T) {
	p := pagedTwice("a", 5*time.Minute)
	p.Ack = &incident.Ack{Note: "on it"}

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.Equal(t, NoisyPagedSelfCleared, got[0].Kind)
	assert.Contains(t, got[0].Evidence, " It was acknowledged.")
}

func TestNoisyPagesMustAllClearWithinTheLimit(t *testing.T) {
	p := pagedTwice("a", 5*time.Minute)
	p.History[1] = noisyOcc(20*time.Hour, noisyPageClear+time.Minute,
		true)

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.Equal(t, NoisyRecurring, got[0].Kind)
}

func TestNoisyPageClearingAtTheLimitCounts(t *testing.T) {
	got := noisyOf(pagedTwice("a", noisyPageClear))

	require.Len(t, got, 1)
	assert.Equal(t, NoisyPagedSelfCleared, got[0].Kind)
}

func TestNoisyNeedsTwoPagesToBePagedSelfCleared(t *testing.T) {
	p := noisyIssue("a", incident.Page,
		noisyOcc(30*time.Hour, 2*time.Minute, false),
		noisyOcc(20*time.Hour, 2*time.Minute, false))

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.Equal(t, 1, countPaged(p))
	assert.Equal(t, NoisyRecurring, got[0].Kind)
}

// countPaged is how many of the occurrences of p paged.
func countPaged(p incident.Incident) int {
	n := 0
	for _, o := range occurrencesOf(p) {
		if o.page {
			n++
		}
	}
	return n
}

func TestNoisyPersonsChangeIsNotSelfCleared(t *testing.T) {
	changes := map[string]func(*incident.Occurrence){
		"rolled back": func(o *incident.Occurrence) {
			o.Fix = incident.FixRollback
		},
		"fix by person": func(o *incident.Occurrence) {
			o.FixBy = "alice"
		},
		"fix what": func(o *incident.Occurrence) {
			o.FixWhat = "image"
		},
		"rollout": func(o *incident.Occurrence) {
			o.Trigger = incident.TriggerRollout
		},
	}
	for name, change := range changes {
		p := pagedTwice("a", 5*time.Minute)
		change(&p.History[0])

		got := noisyOf(p)

		require.Len(t, got, 1, name)
		assert.Equal(t, NoisyRecurring, got[0].Kind, name)
		assert.Empty(t, got[0].Setting, name)
	}
}

func TestNoisyCurrentIssueStillOpenIsNotSelfCleared(t *testing.T) {
	p := pagedTwice("a", 5*time.Minute)
	p.State = incident.Open
	p.Resolved = time.Time{}

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.Equal(t, NoisyRecurring, got[0].Kind)
}

func TestNoisyTrafficLossGetsNoSetting(t *testing.T) {
	a := pagedTwice("a", 5*time.Minute)
	b := pagedTwice("b", 5*time.Minute)
	risky := func(p incident.Incident) bool { return p.ID == "a" }

	got := noisiest([]incident.Incident{a, b}, testEpoch,
		func(s string) string { return s }, risky)

	require.Len(t, got, 2)
	for _, it := range got {
		assert.Equal(t, NoisyPagedSelfCleared == it.Kind, it.ID == "b")
	}
	lost := got[0]
	if lost.ID != "a" {
		lost = got[1]
	}
	assert.Equal(t, NoisyRecurring, lost.Kind)
	assert.Empty(t, lost.Setting)
	assert.Contains(t, lost.Advice, "no setting")
	// One workload that lost traffic does not make the reason wide.
	other := got[0]
	if other.ID != "b" {
		other = got[1]
	}
	assert.Empty(t, other.Setting)
}

func TestNoisyCriticalRootsGetNoSetting(t *testing.T) {
	for _, kind := range []string{"Service", "Node", "ValidatingWebhook"} {
		p := noisyIssue("a", incident.Notify,
			noisyOcc(30*time.Hour, time.Minute, false),
			noisyOcc(20*time.Hour, time.Minute, false),
			noisyOcc(10*time.Hour, time.Minute, false))
		p.Root.Kind = inventory.Kind(kind)

		got := noisyOf(p)

		require.Len(t, got, 1, kind)
		assert.Equal(t, NoisyRecurring, got[0].Kind, kind)
		assert.Empty(t, got[0].Setting, kind)
	}
}
