package dashboard

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// InsightDay is one calendar day of the last week (YYYY-MM-DD in the
// requested zone): the issues that opened, those that resolved, the
// openings that paged and those no message reached (untold: settled,
// recovered or moved before alerting, counted as /api/trends counts
// them, told_counts.go). Untold openings are in Opened too.
type InsightDay struct {
	Date     string `json:"date"`
	Opened   int    `json:"opened"`
	Resolved int    `json:"resolved"`
	Paged    int    `json:"paged"`
	Untold   int    `json:"untold"`
	// Unproven counts the openings decided to be told that no kept
	// record shows a channel accepted (proven.go).
	Unproven int `json:"unproven,omitempty"`
	// ResolvedAlerted counts the resolves of issues someone is known to
	// have been alerted about; ResolvedConfirmed those that did not
	// settle on their own.
	ResolvedAlerted   int `json:"resolvedAlerted"`
	ResolvedConfirmed int `json:"resolvedConfirmed"`
	// Seconds is how much of the day has passed (the whole day before
	// today), and OffSeconds how much of it kwatch was not running
	// (insights_offline.go): a day it was off all along is not a quiet
	// day.
	Seconds    int `json:"seconds"`
	OffSeconds int `json:"offSeconds"`
}

// insightDays counts the last trendDays days in zone, today last, as
// /api/trends and the today card count them: every opening kwatch
// kept (reopens included), every resolve (earlier occurrences
// included, a superseded incident not), quiet issues left out. An
// earlier occurrence paged when it was urgent; the current one pages
// when the issue is urgent now.
func insightDays(
	items []incident.Incident, now time.Time, zone *time.Location,
	proof ...provenFunc,
) []InsightDay {
	proven := pickProof(proof)
	w := newTrendWeek(now, zone)
	out := make([]InsightDay, trendDays)
	for i := range out {
		out[i].Date = w.start.AddDate(0, 0, i).Format(time.DateOnly)
	}
	at := func(t time.Time) *InsightDay {
		if t.After(now) {
			return nil
		}
		if i := w.day(t); i >= 0 {
			return &out[i]
		}
		return nil
	}
	for _, p := range items {
		if p.Tier == incident.Silent {
			continue
		}
		for _, opened := range openings(p) {
			if day := at(opened); day != nil {
				day.addOpening(p, opened, proven)
			}
		}
		for _, resolved := range resolves(p) {
			if day := at(resolved); day != nil {
				day.Resolved++
			}
		}
		for _, r := range resolvesTold(p) {
			if day := at(r.resolved); day != nil {
				day.ResolvedConfirmed++
				if proven.of(p, r.opened, r.resolved) {
					day.ResolvedAlerted++
				}
			}
		}
	}
	return out
}

// addOpening counts the opening of p at opened on d: as opened, and
// as untold, unproven or (when urgent) paged.
func (d *InsightDay) addOpening(
	p incident.Incident, opened time.Time, proven provenFunc,
) {
	d.Opened++
	told := openingTold(p, opened)
	if !told {
		d.Untold++
	}
	switch {
	case !proven.of(p, opened, closedOf(p, opened)):
		if told {
			d.Unproven++
		}
	case paged(p, opened):
		d.Paged++
	}
}

// paged reports whether the opening of p at opened paged: an earlier
// occurrence that opened then and paged, or the current one while p
// is urgent.
func paged(p incident.Incident, opened time.Time) bool {
	for _, o := range p.History {
		if o.Opened.Equal(opened) {
			return o.Page
		}
	}
	return !opened.Before(p.Opened) && p.Tier == incident.Page &&
		!p.Untold()
}

// resolves are the times p resolved: its earlier occurrences and p
// itself when it is resolved, neither superseded nor split.
func resolves(p incident.Incident) []time.Time {
	var out []time.Time
	for _, o := range p.History {
		if !o.Resolved.IsZero() && !o.Split {
			out = append(out, o.Resolved)
		}
	}
	if p.State == incident.Resolved && !closedElsewhere(p) &&
		!p.Resolved.IsZero() {
		out = append(out, p.Resolved)
	}
	return out
}
