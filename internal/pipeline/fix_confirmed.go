package pipeline

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// A recovery that stayed healthy for incident.ConfirmWindow is told once,
// quietly, in the thread its resolve went to. Only an incident whose
// resolve reached chat as its own message has such a thread: one a digest,
// listing or roll-up carried, or that only the pagers heard, says nothing.

// noteResolveTold records that the resolve msg of d reached chat in the
// incident's own thread. A resolve a listing carried names that listing
// (ChatCarrier), and an alert-only incident has no thread.
func (a *announcer) noteResolveTold(
	d incident.Decision, msg notification.Message,
) {
	if msg.ChatCarrier != "" || d.Incident.AlertOnly() {
		return
	}
	a.incidents.NoteResolveTold(d.Incident.ID)
}

// confirmFixes hands the thread of each recovery confirmed since the last
// tick its follow-up. A scope that no longer wants the incident (a
// silence, a maintenance window) and the Community edition say nothing.
func (a *announcer) confirmFixes(ctx context.Context, now time.Time) {
	for _, p := range a.incidents.TakeConfirmed() {
		if a.scope != nil && !a.scope(p) {
			continue
		}
		msg, ok := a.messages.WriteFixConfirmed(p, now)
		if !ok {
			continue
		}
		a.sink(ctx, incident.Decision{Incident: p,
			Action: incident.Update, Reason: incident.ReasonFixConfirmed},
			msg)
	}
}
