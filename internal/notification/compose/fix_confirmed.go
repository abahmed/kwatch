package compose

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// WriteFixConfirmed composes the follow-up of a told recovery that stayed
// healthy for incident.ConfirmWindow: "Fix confirmed: healthy for 30
// minutes. Rollback to revision 13 held." It is nothing
// but a line for the thread of the resolve (Message.Confirmation). Who
// fixed it is a fix fact: like "The rollback did not hold", it is Pro
// detail, and Community says nothing, so ok is false there and for an
// incident that was not confirmed.
func (w Writer) WriteFixConfirmed(
	p incident.Incident, now time.Time,
) (msg notification.Message, ok bool) {
	if w.Community || !p.Recovery.Confirmed() {
		return notification.Message{}, false
	}
	d := incident.Decision{Incident: p, Action: incident.Update,
		Reason: incident.ReasonFixConfirmed}
	f := gatherFacts(d, now, nil)
	route := routeOfMessage(incident.Resolve, p, f.members)
	// Not a page and not a resolve: nothing keyed on either reads it.
	route.Severity = "info"
	msg = notification.Message{
		Key: p.ID, DedupKey: p.AlertKey, Revision: p.Revision,
		Status: notification.StatusLow, Confirmation: true,
		SkipPaging: true, Route: route,
	}
	fill(&msg, notification.MarkerResolved,
		arrange(fixConfirmedSentences(f)))
	return msg, true
}

// fixConfirmedSentences say that the recovery held, and credit the
// change it followed when kwatch saw one.
func fixConfirmedSentences(f caseFacts) []sentence {
	text := "Fix confirmed: healthy for " +
		minutesWords(incident.ConfirmWindow) + "."
	if held := fixHeldWords(f.p); held != "" {
		text += " " + held
	}
	return []sentence{{part: partLead, text: text}}
}

// fixHeldWords credit the fix: "Rollback to revision 13 held." Nothing
// when no change was seen, or when it is only "change", which names
// nothing.
func fixHeldWords(p incident.Incident) string {
	what := p.FixWords()
	if what == "" || what == string(incident.FixChange) {
		return ""
	}
	return upperFirst(what) + " held."
}
