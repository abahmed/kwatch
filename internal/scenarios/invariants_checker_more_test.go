package scenarios

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func TestInvariantCauseHasRecord(t *testing.T) {
	t.Parallel()
	root := inventory.EntityID{Kind: kube.KindNode, Name: "n1"}
	proof := []rootcause.Proof{{}}
	full := rootcause.CauseRecord{Rule: "r", Root: root, Proof: proof}
	assertCaught(t, "I2.cause-without-record",
		notify("api keeps crashing because node n1 is full."),
		notify("api keeps crashing because node n1 is full.",
			withCause(full, "high")))
	noRule := rootcause.CauseRecord{Root: root, Proof: proof}
	assert.Contains(t, rulesOf(notify("api keeps crashing.",
		withCause(noRule, "likely"))), "I2.cause-without-record")
	// A message that names no single incident has no record to check.
	summary := notify("kwatch found two problems; api crashes because x.")
	summary.Dec = incident.Decision{}
	assert.NotContains(t, rulesOf(summary), "I2.cause-without-record")
}

func TestInvariantCauseHasEvidence(t *testing.T) {
	t.Parallel()
	root := inventory.EntityID{Kind: kube.KindNode, Name: "n1"}
	bare := rootcause.CauseRecord{Rule: "r", Root: root}
	backed := bare
	backed.Proof = []rootcause.Proof{{}}
	assertCaught(t, "I2.cause-without-evidence",
		notify("api keeps crashing.", withCause(bare, "high")),
		notify("api keeps crashing.", withCause(backed, "high")))
	withFact := notify("api keeps crashing.", withCause(bare, "high"),
		func(m *invMsg) {
			m.Dec.Facts.Evidence = []incident.Fact{{}}
		})
	assert.NotContains(t, rulesOf(withFact), "I2.cause-without-evidence")
}

func TestInvariantNoPrediction(t *testing.T) {
	t.Parallel()
	assertCaught(t, "I4.prediction",
		notify("The disk will be full in 3 hours."),
		notify("The disk is full."))
	// The short lead is checked too.
	short := notify("api is down.", func(m *invMsg) {
		m.Msg.Short = "api is about to fail."
	})
	assert.Contains(t, rulesOf(short), "I4.prediction")
	// Application text is not kwatch's wording.
	assert.Empty(t, rulesOf(notify(`It logs "disk will be full".`)))
}

func TestInvariantChangeTimeMatches(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 29, 14, 2, 0, 0, time.UTC)
	cause := rootcause.CauseRecord{Rule: "r", Proof: []rootcause.Proof{{}},
		Root:   inventory.EntityID{Name: "api"},
		Change: &inventory.Change{At: at}}
	assertCaught(t, "I5.change-time",
		notify("api is down after the 14:09 UTC release.",
			withCause(cause, "high")),
		notify("api is down after the 14:02 UTC release.",
			withCause(cause, "high")))
}

func TestInvariantRollupCount(t *testing.T) {
	t.Parallel()
	roll := func(members int) invMsg {
		m := notify("kwatch (prod) found three new problems at the same time.")
		m.Dec = incident.Decision{}
		m.Msg.Members = make([]string, members)
		return m
	}
	assertCaught(t, "I5.rollup-count", roll(2), roll(3))
}

func TestInvariantDigestCounts(t *testing.T) {
	t.Parallel()
	digest := func(opened, ongoing int) invMsg {
		m := notify("kwatch summary: two new low-priority problems and " +
			"one problem still open.")
		m.Dec = incident.Decision{}
		m.Msg.Marker = notification.MarkerLow
		m.Msg.Route.Severity = "info"
		m.Msg.Listed = &notification.Listed{Opened: opened,
			Ongoing: ongoing}
		return m
	}
	assertCaught(t, "I5.digest-opened-count", digest(1, 1), digest(2, 1))
	assertCaught(t, "I5.digest-ongoing-count", digest(2, 0), digest(2, 1))
}

func TestInvariantImpactCount(t *testing.T) {
	t.Parallel()
	impact := func(n int) func(*invMsg) {
		return func(m *invMsg) {
			for i := 0; i < n; i++ {
				m.Dec.Incident.Impact = append(m.Dec.Incident.Impact,
					inventory.EntityID{Kind: kube.KindDeployment,
						Name: string(rune('a' + i))})
			}
		}
	}
	text := "kube-proxy is failing, affecting three workloads."
	assertCaught(t, "I5.impact-count", notify(text, impact(2)),
		notify(text, impact(3)))
}

// TestInvariantHelpers pins the text helpers the rules lean on.
func TestInvariantHelpers(t *testing.T) {
	t.Parallel()
	assert.True(t, mentions("api is down", "api"))
	assert.False(t, mentions("api-config is down", "api"))
	assert.False(t, mentions("shop/api is down", "api"))
	n, ok := number("three")
	assert.True(t, ok)
	assert.Equal(t, 3, n)
	n, ok = number("12")
	assert.True(t, ok)
	assert.Equal(t, 12, n)
	_, ok = number("many")
	assert.False(t, ok)
	assert.Equal(t, []string{"a", "b", "c"},
		sentences("a. b; c.\n"))
}
