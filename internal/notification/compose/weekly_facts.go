package compose

import (
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// WeeklyWindow is how far back a weekly summary looks when it is not
// given its window (WeeklyInput.From).
const WeeklyWindow = 7 * 24 * time.Hour

// Limits of one weekly summary: items per block and lines in all.
const (
	weeklyMaxRepeated = 3
	weeklyMaxOpen     = 3
	weeklyMaxLines    = 12
	// WeeklyMinGap is the shortest stretch of not running that is said.
	WeeklyMinGap = time.Hour
)

// WeeklyGap is a stretch in which kwatch was not running.
type WeeklyGap struct{ From, To time.Time }

// WeeklyInput is everything a weekly summary is written from: the
// incidents as they are now (resolved ones included, with their
// History), and what kwatch knows of itself.
type WeeklyInput struct {
	// Now is the send time: what is open is told as of now.
	Now time.Time
	// From and To are the window the summary counts: from the
	// scheduled time of the previous summary to that of this one, so
	// consecutive summaries share no hour and miss none, a late send
	// and a clock change included. A zero To is Now; a zero From is
	// the WeeklyWindow before To.
	From, To time.Time
	// Since is when kwatch first ran, or zero when unknown. A summary
	// that starts later than the window says so.
	Since time.Time
	// Incidents are every incident of the published view.
	Incidents []incident.Incident
	// Gaps are the stretches kwatch was not running inside the window.
	Gaps []WeeklyGap
	// Channel is the provider the message is for.
	Channel string
}

// occurrenceFact is one told occurrence of a problem: an incident, or
// an earlier occurrence in its History.
type occurrenceFact struct {
	key      string
	label    string
	opened   time.Time
	resolved time.Time
	fix      incident.Fix
	fixWhat  string
}

type openFact struct {
	label string
	since time.Time
}

// weeklyFacts are the numbers and names of one window.
type weeklyFacts struct {
	// now is the send time, which the stamps are written against.
	now              time.Time
	opened, resolved int
	repeated         []repeatedFact
	longest          *longestFact
	open             []openFact
	gaps             []WeeklyGap
}

type repeatedFact struct {
	label string
	count int
	ended map[string]int
	order []string
}

type longestFact struct {
	label    string
	duration time.Duration
	resolved time.Time
	since    time.Time
}

// empty reports a window in which no incident people were told about
// opened or resolved.
func (f weeklyFacts) empty() bool { return f.opened+f.resolved == 0 }

// window is the stretch in counts: From to To (see WeeklyInput).
func (in WeeklyInput) window() (from, to time.Time) {
	from, to = in.From, in.To
	if to.IsZero() {
		to = in.Now
	}
	if from.IsZero() {
		from = to.Add(-WeeklyWindow)
	}
	return from, to
}

// collectWeekly reads the facts of in's window.
func collectWeekly(in WeeklyInput) weeklyFacts {
	start, end := in.window()
	facts := weeklyFacts{now: in.Now}
	var occurrences []occurrenceFact
	for _, inc := range in.Incidents {
		if inc.SupersededBy != "" {
			continue
		}
		occurrences = append(occurrences, occurrencesOf(inc)...)
		if o, ok := openNow(inc); ok {
			facts.open = append(facts.open, o)
		}
	}
	for _, o := range occurrences {
		if within(o.opened, start, end) {
			facts.opened++
		}
		if within(o.resolved, start, end) {
			facts.resolved++
		}
	}
	facts.repeated = repeatedOf(occurrences, start, end)
	facts.longest = longestOf(occurrences, start, end)
	sort.SliceStable(facts.open, func(i, j int) bool {
		return facts.open[i].since.Before(facts.open[j].since)
	})
	facts.gaps = gapsIn(in.Gaps, start)
	return facts
}

// within reports t in [from, to): the end of one window is the start
// of the next, and a moment is counted in one of them only.
func within(t, from, to time.Time) bool {
	return !t.IsZero() && !t.Before(from) && t.Before(to)
}

// told reports an incident people were told about: a message reached
// them, or one is on its way. An announcement dropped before it went
// out (a digest blip that recovered first) is not (incident.Untold).
func told(inc incident.Incident) bool {
	return !inc.Untold()
}

// occurrencesOf lists the told occurrences of inc: its History and the
// incident itself. Silent blips are never listed, nor is a split (its
// failures went on in the incidents they went to, which list them), as
// a superseded incident is not.
func occurrencesOf(inc incident.Incident) []occurrenceFact {
	var out []occurrenceFact
	label := weeklyLabel(inc)
	for _, o := range inc.History {
		if !o.Told() || o.Opened.IsZero() || o.Split {
			continue
		}
		key := o.Fingerprint
		if key == "" {
			key = inc.ID + "/" + string(o.Mode)
		}
		out = append(out, occurrenceFact{key: key, label: label,
			opened: o.Opened, resolved: o.Resolved, fix: o.Fix,
			fixWhat: o.FixWhat})
	}
	if !told(inc) || inc.Opened.IsZero() || inc.EndedApart() {
		return out
	}
	o := occurrenceFact{
		key: incident.FingerprintOf(inc.Root,
			incident.TriggerOf(inc.Cause), inc.Mode),
		label: label, opened: inc.Opened, fix: inc.Fix,
	}
	if inc.State == incident.Resolved {
		o.resolved = inc.Resolved
	}
	return append(out, o)
}

// weeklyLabel is the problem title the alert used, with the cause said
// to be unclear when the alert said so. Never a guess.
func weeklyLabel(inc incident.Incident) string {
	label := inc.Problem
	switch {
	case label != "":
	case inc.Mode != "":
		label = inc.Root.Name + ", " + string(inc.Mode)
	default:
		label = inc.Root.Name
	}
	if inc.CauseUnclear {
		label += ", cause not clear"
	}
	return label
}

// openNow reports an incident that is open and told about.
func openNow(inc incident.Incident) (openFact, bool) {
	switch inc.State {
	case incident.Open, incident.Recovering, incident.Flapping:
	default:
		return openFact{}, false
	}
	if !told(inc) {
		return openFact{}, false
	}
	return openFact{label: weeklyLabel(inc), since: inc.Opened}, true
}

func gapsIn(gaps []WeeklyGap, start time.Time) []WeeklyGap {
	var out []WeeklyGap
	for _, g := range gaps {
		if g.To.After(start) && g.To.Sub(g.From) > WeeklyMinGap {
			out = append(out, g)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].To.Sub(out[i].From) > out[j].To.Sub(out[j].From)
	})
	return out
}
