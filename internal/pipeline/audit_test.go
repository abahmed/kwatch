package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func auditIncident(
	cause *rootcause.CauseRecord, members ...inventory.EntityID,
) incident.Incident {
	p := incident.Incident{
		ID: "p1", Root: inventory.EntityID{
			Kind: "deployment", Namespace: "shop", Name: "api"},
		Cause: cause, Tier: incident.Page, Revision: 2, Digest: "h1",
		Members: map[detection.Key]detection.Finding{},
		Impact:  []inventory.EntityID{{Kind: "service", Name: "api"}},
	}
	for _, id := range members {
		s := detection.Finding{Entity: id, Reason: "CrashLoopBackOff"}
		p.Members[s.Key()] = s
	}
	return p
}

func TestAuditEntryRecordsDecision(t *testing.T) {
	pod := inventory.EntityID{Kind: "pod", Namespace: "shop", Name: "api-1"}
	p := auditIncident(&rootcause.CauseRecord{
		Root: inventory.EntityID{Kind: "deployment", Namespace: "shop",
			Name: "api"},
		Summary: "the rollout that changed the image",
	}, pod)
	p.Previous = "p0"
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	entry := AuditEntry(incident.Decision{
		Action: incident.Announce, Incident: p, Reason: "settled",
	}, notification.Message{
		Confidence: "high",
		Route: notification.Route{Reasons: []string{"CrashLoopBackOff"},
			Severity: "critical"},
	}, at)

	assert.Equal(t, audit.Entry{
		Timestamp: at, Action: audit.ActionCreate, Incident: "p1",
		Namespace: "shop", Reason: "CrashLoopBackOff",
		Severity: "critical", Root: "deployment/shop/api", Tier: "page",
		Revision: 2, AffectedCount: 1, CauseState: audit.CauseKnown,
		RootCause:      "the rollout that changed the image",
		Confidence:     "high",
		DecisionReason: "settled", ContentHash: "h1@confirmed", Previous: "p0",
		Level:   audit.LevelError,
		Message: "deployment/api in shop: alert sent (settled)",
	}, entry)
}

// An update still routed on a reason an earlier message named logs only
// the reasons that hold now as its reason; the routed ones are apart.
func TestAuditEntryReasonIsWhatHoldsNow(t *testing.T) {
	pod := inventory.EntityID{Kind: "pod", Namespace: "shop", Name: "api-1"}
	d := incident.Decision{Action: incident.Update,
		Incident: auditIncident(nil, pod)}

	entry := AuditEntry(d, notification.Message{Route: notification.Route{
		Reasons: []string{"CrashLoopBackOff", "NodeNotReady"},
		Current: []string{"CrashLoopBackOff"}}}, time.Time{})

	assert.Equal(t, "CrashLoopBackOff", entry.Reason)
	assert.Equal(t, "CrashLoopBackOff,NodeNotReady", entry.RoutedReasons)
}

// The entry says how a decision reaches people when not as a message of
// its own.
func TestAuditEntryRecordsDelivery(t *testing.T) {
	pod := inventory.EntityID{Kind: "pod", Namespace: "shop", Name: "api-1"}
	p := auditIncident(nil, pod)
	d := incident.Decision{Action: incident.Announce, Incident: p}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	own := AuditEntry(d, notification.Message{}, at)
	carried := AuditEntry(d, notification.Message{Carrier: "digest"}, at)
	paging := AuditEntry(d, notification.Message{PagingOnly: true}, at)

	assert.Empty(t, own.Delivery)
	assert.Equal(t, "digest", carried.Delivery)
	assert.Equal(t, "paging", paging.Delivery)
}

func TestAuditCauseState(t *testing.T) {
	pod := inventory.EntityID{Kind: "pod", Namespace: "shop", Name: "api-1"}
	self := &rootcause.CauseRecord{Root: pod}
	change := &rootcause.CauseRecord{Root: pod, Change: &inventory.Change{}}

	assert.Equal(t, audit.CauseUnknown, causeState(auditIncident(nil, pod)))
	assert.Equal(t, audit.CauseSelf, causeState(auditIncident(self, pod)))
	assert.Equal(t, audit.CauseKnown, causeState(auditIncident(change, pod)))
}

func TestAuditReminderHashDiffersFromTheAnnouncement(t *testing.T) {
	p := auditIncident(nil)
	p.Reminded = time.Date(2026, 9, 29, 16, 0, 0, 0, time.UTC)
	at := p.Reminded
	update := incident.Decision{Action: incident.Update, Incident: p}
	reminder := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonReminder}
	plain := AuditEntry(update, notification.Message{}, at)
	again := AuditEntry(reminder, notification.Message{}, at)
	assert.Equal(t, "h1", plain.ContentHash)
	assert.NotEqual(t, plain.ContentHash, again.ContentHash)
}

// A roll-up, startup summary or digest is not about one incident: its
// entry says it is a summary, names no root, and lists what it carries.
func TestAuditEntryOfASummaryHasNoIncidentRoot(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	entry := AuditEntry(incident.Decision{Reason: "roll-up"},
		notification.Message{Members: []string{"p1", "p2"}}, at)

	assert.Equal(t, audit.ActionSummary, entry.Action)
	assert.Empty(t, entry.Root)
	assert.Equal(t, "roll-up", entry.DecisionReason)
	assert.Equal(t, []string{"p1", "p2"}, entry.Items)
	assert.Equal(t, 2, entry.Opened)
	assert.Equal(t, audit.LevelInfo, entry.Level)
	assert.Equal(t, "summary sent (roll-up)", entry.Message)
}

// The restored-incidents summary has no incident of its own; its entry
// still names the incidents it covers, from the message's listing.
func TestAuditEntryOfRestoredSummaryNamesIncidents(t *testing.T) {
	at := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)
	msg := notification.Message{Listed: &notification.Listed{
		Opened: 552, Items: []string{
			"inc-1: deployment/shop/api tier=notify reasons=OOMKilled"}}}

	entry := AuditEntry(incident.Decision{Reason: "restored incidents"},
		msg, at)

	assert.Equal(t, audit.ActionSummary, entry.Action)
	assert.Equal(t, "restored incidents", entry.DecisionReason)
	assert.Equal(t, 552, entry.Opened)
	assert.Equal(t, msg.Listed.Items, entry.Items)
}

// A digest's entry says how many lines it rendered and quotes its
// grouped, unchanged and wake-up lines.
func TestAuditEntryOfADigestCarriesTheRenderedSummary(t *testing.T) {
	at := time.Date(2026, 10, 13, 8, 0, 0, 0, time.UTC)
	msg := notification.Message{Listed: &notification.Listed{
		Opened: 2, Lines: 7, Summaries: []string{
			"11 expired TLS Secrets that no pod or Ingress references",
			"19 more still failing, unchanged"}}}

	entry := AuditEntry(incident.Decision{Reason: "digest"}, msg, at)

	assert.Equal(t, 7, entry.Lines)
	assert.Equal(t, msg.Listed.Summaries, entry.Summaries)
}
