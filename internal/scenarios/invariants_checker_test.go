package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// The checker is tested before it is trusted: every invariant must
// catch a planted bad message and pass a good one, or a silent checker
// would hide the bugs it exists to find.

// notify is a healthy-looking notify-tier announcement of note.
func notify(note string, mods ...func(*invMsg)) invMsg {
	m := invMsg{
		Msg: notification.Message{
			Note: note, Short: note, Marker: notification.MarkerNotify,
			Status: notification.StatusWarning,
			Route:  notification.Route{Severity: "warning"},
		},
		Dec: incident.Decision{Action: incident.Announce,
			Incident: incident.Incident{
				Tier: incident.Notify, State: incident.Open}},
	}
	for _, mod := range mods {
		mod(&m)
	}
	return m
}

// failing adds a failing member of kind and name to the incident.
func failing(kind inventory.Kind, name string) func(*invMsg) {
	return func(m *invMsg) {
		in := &m.Dec.Incident
		if in.Members == nil {
			in.Members = map[detection.Key]detection.Finding{}
		}
		e := inventory.EntityID{Kind: kind, Namespace: "shop", Name: name}
		in.Members[detection.Key{Entity: e, Reason: "x"}] =
			detection.Finding{Entity: e, Health: detection.Failing}
	}
}

// withCause gives the incident a cause record and a stated confidence.
func withCause(c rootcause.CauseRecord, level string) func(*invMsg) {
	return func(m *invMsg) {
		m.Dec.Incident.Cause = &c
		m.Msg.Confidence = level
	}
}

func rulesOf(m invMsg) []string {
	var out []string
	for _, v := range checkInvariants(m) {
		out = append(out, v.Rule)
	}
	return out
}

func assertCaught(t *testing.T, rule string, bad, good invMsg) {
	t.Helper()
	assert.Contains(t, rulesOf(bad), rule, "planted bad message")
	assert.NotContains(t, rulesOf(good), rule, "good message")
}

func TestInvariantReadinessContradiction(t *testing.T) {
	t.Parallel()
	assertCaught(t, "I1.readiness-absent-and-failing",
		notify("api in shop is not ready: its readiness check fails "+
			"(HTTP 503). It has no readiness probe."),
		notify("api in shop is not ready: its readiness check fails "+
			"(HTTP 503)."))
	// Quoted application text is not kwatch's claim.
	assert.Empty(t, rulesOf(notify(
		`api fails with "readiness check failed". It has no readiness probe.`)))
}

func TestInvariantCauseStatedAndUnclear(t *testing.T) {
	t.Parallel()
	cause := rootcause.CauseRecord{Rule: "r", Root: inventory.EntityID{
		Name: "n1"}}
	assertCaught(t, "I1.cause-stated-and-unclear",
		notify("api keeps crashing because node n1 is full. "+
			"The cause is not clear yet.", withCause(cause, "high")),
		notify("api keeps crashing. The cause is not clear yet."))
	// The cause being outside the cluster's view says no cause is known.
	assert.NotContains(t, rulesOf(notify("Node n1 has not reported; the "+
		"cause is outside the cluster's view.")), "I2.cause-without-record")
}

func TestInvariantCauseGivenButHealthy(t *testing.T) {
	t.Parallel()
	assertCaught(t, "I1.cause-given-but-healthy",
		notify("api is failing because node n3 looks healthy."),
		notify("api is failing because node n3 is what the failing "+
			"workloads have in common, though it looks healthy."))
	assertCaught(t, "I1.cause-given-but-healthy",
		notify("api is failing because node n3 looks healthy."),
		notify("api is failing; node n3 is what the failing workloads "+
			"have in common, though it looks healthy."))
}

func TestInvariantRecoveredWhileFailing(t *testing.T) {
	t.Parallel()
	bad := notify("cart in shop is healthy again.",
		failing(kube.KindDeployment, "cart"))
	good := notify("search in shop is healthy again.",
		failing(kube.KindDeployment, "cart"))
	assertCaught(t, "I1.recovered-but-open", bad, good)
	// A resolve may say it, and "failing again after it recovered" is a
	// relapse, not a recovery.
	resolve := bad
	resolve.Dec.Action = incident.Resolve
	assert.NotContains(t, rulesOf(resolve), "I1.recovered-but-open")
	assert.NotContains(t, rulesOf(notify(
		"cart in shop is failing again after it recovered.",
		failing(kube.KindDeployment, "cart"))), "I1.recovered-but-open")
}

func TestInvariantSeverityAgreesWithTier(t *testing.T) {
	t.Parallel()
	page := func(m *invMsg) {
		m.Dec.Incident.Tier = incident.Page
		m.Msg.Marker = notification.MarkerPage
		m.Msg.Status = notification.StatusCritical
		m.Msg.Route.Severity = "critical"
	}
	assertCaught(t, "I1.severity-tier-marker",
		notify("api is down.", func(m *invMsg) {
			m.Dec.Incident.Tier = incident.Page
		}), notify("api is down.", page))
	assertCaught(t, "I1.severity-marker-route",
		notify("api is down.", func(m *invMsg) {
			m.Msg.Route.Severity = "critical"
		}), notify("api is down."))
	assertCaught(t, "I1.severity-resolved-marker",
		notify("Moved: now part of another failure.", func(m *invMsg) {
			m.Msg.Status = notification.StatusResolved
			m.Dec.Action = incident.Resolve
		}), notify("api is healthy again.", func(m *invMsg) {
			m.Msg.Status = notification.StatusResolved
			m.Msg.Marker = notification.MarkerResolved
			m.Dec.Action = incident.Resolve
		}))
	// A message that says the failures moved to another incident
	// closes nothing as recovered: it keeps the marker of its tier.
	moved := func(marker string) func(*invMsg) {
		return func(m *invMsg) {
			m.Msg.Status = notification.StatusResolved
			m.Msg.Marker = marker
			m.Dec.Action = incident.Resolve
			m.Dec.Incident.SupersededBy = "inc-2"
		}
	}
	assertCaught(t, "I1.severity-resolved-marker",
		notify("Moved: now part of another failure.", moved(
			notification.MarkerPage)),
		notify("Moved: now part of another failure.", moved(
			notification.MarkerNotify)))
}

func TestInvariantSeverityWords(t *testing.T) {
	t.Parallel()
	assertCaught(t, "I1.severity-word-loud-below-page",
		notify("This is a critical outage of api."),
		notify("Priority class batch-critical does not exist."))
	assertCaught(t, "I1.severity-word-quiet-on-page",
		notify("Not urgent: api is down.", func(m *invMsg) {
			m.Msg.Marker = notification.MarkerPage
			m.Msg.Route.Severity = "critical"
			m.Dec.Incident.Tier = incident.Page
		}), notify("api is down."))
}

func TestInvariantFailingNotCalledFine(t *testing.T) {
	t.Parallel()
	api := failing(kube.KindDeployment, "api")
	assertCaught(t, "I3.named-failing-called-fine",
		notify("api in shop keeps crashing. api is healthy.", api),
		notify("api in shop keeps crashing. worker is healthy.", api))
	// One failing replica next to healthy ones is a comparison, not a
	// claim that the failing entity is fine.
	assert.NotContains(t, rulesOf(notify(
		"2 failing replicas share node n1 while 1 runs healthy.",
		failing(kube.KindNode, "n1"))), "I3.named-failing-called-fine")
}

func TestInvariantCheckedKindIsFailing(t *testing.T) {
	t.Parallel()
	text := "Cause not found yet: its node and registry are healthy and " +
		"unchanged."
	assertCaught(t, "I3.checked-kind-failing",
		notify(text, failing(kube.KindNode, "n3")),
		notify(text, failing(kube.KindDeployment, "api")))
	assert.NotContains(t, rulesOf(notify(
		"Its configuration is healthy and unchanged.",
		failing(kube.KindNode, "n3"))), "I3.checked-kind-failing")
}
