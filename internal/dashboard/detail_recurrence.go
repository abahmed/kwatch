package dashboard

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// recurrenceOf is the incident's 30-day recurrence, nil for a first
// occurrence.
func recurrenceOf(p incident.Incident, now time.Time) *Recurrence {
	ref := now
	if ref.IsZero() {
		ref = lastSeen(p)
	}
	r := p.RecurrenceAt(ref)
	if r.Count < 1 {
		return nil
	}
	out := &Recurrence{Count30d: r.Count, Text: r.Sentence(ref)}
	if f := r.LastFix; f != nil {
		out.LastFix = &RecurrenceFix{What: f.What, Actor: f.Actor, At: f.At}
	}
	return out
}
