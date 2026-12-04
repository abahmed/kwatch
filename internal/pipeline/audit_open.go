package pipeline

import (
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// The audit log must let a reader rebuild which incidents are open: an
// incident is open from its first line until a "resolved" line. Closes
// and reopens that send no message are written as lines of their own
// (LifecycleAuditEntry), and once a UTC day, and at each start, one
// line lists every open incident, so an old one that has said nothing
// for weeks can still be confirmed open.

// unannounced is the Delivery of a line nobody receives as a message.
const unannounced = "unannounced"

// openIncidentsReason is the DecisionReason of the daily line that
// lists the open incidents.
const openIncidentsReason = "open incidents"

// maxOpenIDs bounds the IDs the daily line lists; OpenCount counts all.
const maxOpenIDs = 500

// LifecycleAuditEntry is the audit line of a close or reopen that made
// no decision: a resolve, or for a reopen an update, that nobody
// received as a message.
func LifecycleAuditEntry(ev incident.LifecycleEvent) audit.Entry {
	d := incident.Decision{Action: incident.Resolve,
		Incident: ev.Incident, Reason: ev.Reason}
	if ev.Reopened {
		d.Action = incident.Update
	}
	entry := AuditEntry(d, notification.Message{Carrier: unannounced},
		ev.At)
	if ev.Into != "" {
		entry.Into = ev.Into
	}
	return entry
}

// auditLifecycle writes the closes and reopens that made no decision,
// then, once a day, the open incidents. The steps are taken even when
// nothing records them, so they never pile up.
func (a *announcer) auditLifecycle(now time.Time) {
	events := a.incidents.TakeLifecycleEvents()
	if a.audit == nil {
		return
	}
	for _, ev := range events {
		if a.scope == nil || a.scope(ev.Incident) {
			a.audit(LifecycleAuditEntry(ev))
		}
	}
	day := now.UTC().Truncate(24 * time.Hour)
	if !a.openDay.Equal(day) {
		a.openDay = day
		a.audit(a.openEntry(now))
	}
}

// openEntry lists the open incidents that have audit lines: those a
// decision was made for (Revision), in scope.
func (a *announcer) openEntry(now time.Time) audit.Entry {
	var ids []string
	for _, p := range a.incidents.Incidents() {
		if p.State != incident.Resolved && p.Revision > 0 &&
			(a.scope == nil || a.scope(p)) {
			ids = append(ids, p.ID)
		}
	}
	sort.Strings(ids)
	entry := audit.Entry{Timestamp: now, Action: audit.ActionSummary,
		DecisionReason: openIncidentsReason, Delivery: unannounced,
		Open: ids[:min(len(ids), maxOpenIDs)], OpenCount: len(ids),
		Level: audit.LevelInfo}
	entry.Message = audit.Describe(entry)
	return entry
}
