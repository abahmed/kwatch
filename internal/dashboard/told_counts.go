package dashboard

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// Untold openings. An incident that settled, recovered or moved before
// alerting reached nobody: no page and no notification went out. The
// charts count such an opening as untold, never as a page or a
// notification, so "pages this week" matches what people received.

// openingTold reports whether the opening of p at opened reached
// anyone: the current one when a message of the incident did, an
// earlier one when its occurrence was heard. An opening kwatch keeps
// no occurrence for (a blip folded into a recurrence) was not.
func openingTold(p incident.Incident, opened time.Time) bool {
	if !opened.Before(p.Opened) {
		return !p.Untold()
	}
	for _, o := range p.History {
		if o.Opened.Equal(opened) {
			return o.Heard
		}
	}
	return false
}

// addOpening counts the opening of p at opened on d: at p's tier when
// it is known to have been told, else as untold or unproven.
func (d *TrendDay) addOpening(
	p incident.Incident, opened time.Time, proven provenFunc,
) {
	switch {
	case !openingTold(p, opened):
		d.Untold++
	case !proven.of(p, opened, closedOf(p, opened)):
		d.Unproven++
	default:
		d.add(p.Tier)
		return
	}
	d.Total++
}

// closedOf is when the occurrence of p that opened then closed, zero
// while it goes on.
func closedOf(p incident.Incident, opened time.Time) time.Time {
	for _, o := range p.History {
		if o.Opened.Equal(opened) {
			return o.Resolved
		}
	}
	return p.Resolved
}

// toldOnly is the durations of the occurrences someone was alerted
// about.
func toldOnly(ds []trendDuration) []trendDuration {
	var out []trendDuration
	for _, d := range ds {
		if d.told {
			out = append(out, d)
		}
	}
	return out
}

// toldResolve is one resolve after someone was to be alerted.
type toldResolve struct{ opened, resolved time.Time }

// resolvesTold are the resolves of p's told occurrences: its heard
// earlier ones and p itself when it was told.
func resolvesTold(p incident.Incident) []toldResolve {
	var out []toldResolve
	for _, o := range p.History {
		if !o.Resolved.IsZero() && o.Heard && !o.Split {
			out = append(out, toldResolve{o.Opened, o.Resolved})
		}
	}
	if p.State == incident.Resolved && !closedElsewhere(p) &&
		!p.Resolved.IsZero() && !p.Untold() {
		out = append(out, toldResolve{p.Opened, p.Resolved})
	}
	return out
}

// provenOnly is the durations of the occurrences a channel is known to
// have accepted a message of.
func provenOnly(ds []trendDuration) []trendDuration {
	var out []trendDuration
	for _, d := range ds {
		if d.proven {
			out = append(out, d)
		}
	}
	return out
}
