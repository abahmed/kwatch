package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
)

// A superseded incident's resolve names the incident it moved into.
func TestAuditResolveNamesTheIncidentItMovedInto(t *testing.T) {
	p := auditIncident(nil)
	p.SupersededBy = "p9"
	entry := AuditEntry(incident.Decision{Action: incident.Resolve,
		Incident: p, Reason: incident.ReasonSuperseded},
		notification.Message{}, time.Time{})
	assert.Equal(t, "p9", entry.Into)
}

// A close without a decision is a resolved line nobody received, with
// its reason and the incident it moved into; a reopen is an update.
func TestLifecycleAuditEntry(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	closed := LifecycleAuditEntry(incident.LifecycleEvent{
		Incident: auditIncident(nil), Reason: "settled before alerting",
		Into: "p9", At: at})
	assert.Equal(t, audit.ActionResolved, closed.Action)
	assert.Equal(t, "p1", closed.Incident)
	assert.Equal(t, "settled before alerting", closed.DecisionReason)
	assert.Equal(t, "p9", closed.Into)
	assert.Equal(t, "unannounced", closed.Delivery)
	assert.Equal(t, at, closed.Timestamp)

	reopened := LifecycleAuditEntry(incident.LifecycleEvent{
		Incident: auditIncident(nil), Reopened: true,
		Reason: incident.ReasonReopened, At: at})
	assert.Equal(t, audit.ActionUpdate, reopened.Action)
	assert.Equal(t, "reopened", reopened.DecisionReason)
}

// Once a UTC day the open incidents with audit lines are listed in one
// line: a decided incident is, an undecided one is not.
func TestOpenIncidentsAreListedOncePerDay(t *testing.T) {
	m := incident.NewManager(incident.Config{}, nil)
	root := func(name string) inventory.EntityID {
		return inventory.EntityID{Kind: "deployment", Namespace: "shop",
			Name: name}
	}
	day := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	m.Restore([]incident.Record{
		{ID: "b", Root: root("b"), State: incident.Open, Revision: 1,
			Opened: day, Announced: day},
		{ID: "a", Root: root("a"), State: incident.Open, Revision: 3,
			Opened: day, Announced: day},
		{ID: "c", Root: root("c"), State: incident.Settling,
			Opened: day},
	}, time.Time{})
	var lines []audit.Entry
	a := &announcer{incidents: m,
		audit: func(e audit.Entry) { lines = append(lines, e) }}

	a.auditLifecycle(day)
	a.auditLifecycle(day.Add(time.Hour))
	require.Len(t, lines, 1, "one line a day")
	assert.Equal(t, audit.ActionSummary, lines[0].Action)
	assert.Equal(t, "open incidents", lines[0].DecisionReason)
	assert.Equal(t, []string{"a", "b"}, lines[0].Open)
	assert.Equal(t, 2, lines[0].OpenCount)

	a.auditLifecycle(day.Add(24 * time.Hour))
	assert.Len(t, lines, 2, "the next day lists them again")
}
