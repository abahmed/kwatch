package dashboard

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/question"
)

// open are the subject's issues happening now, most urgent first.
func (q asked) open() []incident.Incident {
	var out []incident.Incident
	for _, p := range q.v.Incidents() {
		if activeIssue(p) && q.subject.about(p) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, lookFirst)
	return q.ofNamedKind(out)
}

// recorded are all the subject's issues, newest first, within the period
// when it has dates.
func (q asked) recorded() []incident.Incident {
	var out []incident.Incident
	for _, p := range q.v.Incidents() {
		if !q.subject.about(p) {
			continue
		}
		if q.period.Kind == question.PeriodDated &&
			(!p.Opened.Before(q.period.To) ||
				(!p.Resolved.IsZero() && p.Resolved.Before(q.period.From))) {
			continue
		}
		out = append(out, p)
	}
	slices.SortStableFunc(out, func(a, b incident.Incident) int {
		return cmp.Or(b.Opened.Compare(a.Opened), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func (q asked) problems() (string, []incident.Incident) {
	open := q.open()
	switch {
	case q.period.Kind == question.PeriodDated:
		return q.inPeriod()
	case len(open) == 1:
		return q.describe(open[0]), open
	case len(open) > 1:
		return q.listOpen(open), open
	case guardWords.MatchString(q.text) && q.sinceWhen() &&
		q.allSettings() != "":
		// Since when it runs is told by reply.
		return "", nil
	case q.period.Kind == question.PeriodPast || q.sinceWhen():
		return q.latest()
	}
	return q.healthy(), nil
}

func (q asked) sinceWhen() bool {
	return strings.Contains(q.text, "since when") ||
		strings.Contains(q.text, "how long") ||
		strings.Contains(q.text, "when did")
}

func (q asked) healthy() string {
	if q.subject.whole() {
		return "The cluster is healthy."
	}
	label := q.subject.label()
	if q.subject.name == "" {
		label = upperFirst(label)
	}
	return label + " is healthy."
}

// describe is one issue: its title, cause and one start time.
func (q asked) describe(p incident.Incident) string {
	title := q.localTimes(sentence(titleFor(p, q.s.texts.redact)))
	why := "Cause unknown."
	if toldFix(p) != "" {
		// The title says what is wrong and kwatch knows what to change.
		why = ""
	}
	if told := q.toldWhy(p, title); told != "" {
		why = told
	} else if d := q.s.detailOf(q.v, p); d.Summary != nil &&
		d.Summary.Why.Text != "" {
		why = sentence(d.Summary.Why.Text)
		if d.Summary.Why.Confidence != "high" {
			why = strings.TrimPrefix(why, "Likely cause: ")
			why = strings.TrimPrefix(why, "Likely: ")
			// This text says there is no cause to name.
			if strings.HasPrefix(why, noOutsideCause) {
				why = noOutsideCause + "."
			} else {
				why = "Likely cause: " + why
			}
		}
	}
	start := p.Onset()
	if start.IsZero() {
		start = p.Opened
	}
	verb := "Started "
	if q.seenOnly(start) {
		verb = "Seen since "
	}
	at := verb + q.when(start)
	if older := q.olderCrash(p); older != "" {
		verb = "First seen "
		at = verb + q.when(p.Opened) + ", " + older
	}
	if verb == "Started " && strings.Contains(why, "It started ") {
		why = strings.Replace(why, "It started ",
			"It started at "+q.when(start)+", ", 1)
		at = ""
	}
	return strings.Join(strings.Fields(title+" "+why+" "+
		ending(p, start, at)), " ")
}

// ending closes a description with the start, when the cause did not
// say it, and how the issue stands.
func ending(p incident.Incident, start time.Time, at string) string {
	state := ""
	switch {
	case !p.Resolved.IsZero():
		state = "resolved after " +
			words(max(p.Resolved.Sub(start), time.Minute))
	case p.State == incident.Recovering:
		state = "recovering now"
	}
	switch {
	case at == "" && state == "":
		return ""
	case at == "":
		return upperFirst(state) + "."
	case state == "":
		return at + "."
	}
	return at + ", " + state + "."
}

// brief is an issue in one clause of a list.
func (q asked) brief(p incident.Incident) string {
	title, _ := shortText(titleFor(p, q.s.texts.redact), 90)
	state := q.sinceWords(p)
	if !p.Resolved.IsZero() {
		state = q.when(p.Opened) + ", resolved"
	}
	return strings.TrimSuffix(title, ".") + " (" + state + ")"
}

func (q asked) list(items []incident.Incident) string {
	var out []string
	for _, p := range items[:min(len(items), 3)] {
		out = append(out, q.brief(p))
	}
	text := strings.Join(out, "; ")
	if more := len(items) - 3; more > 0 {
		text += "; and " + plural(more, "more")
	}
	return text + "."
}

func (q asked) listOpen(open []incident.Incident) string {
	on := ""
	if !q.subject.whole() {
		on = " for " + q.subject.label()
	}
	return plural(len(open), "problems are open") + on + ": " + q.list(open)
}

// latest is the newest recorded issue, when nothing is open.
func (q asked) latest() (string, []incident.Incident) {
	all := q.recorded()
	if len(all) == 0 {
		return "kwatch holds no issue for " + q.subject.label() +
				". It keeps resolved issues for 7 days." + q.watched(time.Time{}),
			nil
	}
	return "Nothing is open now. The latest: " + q.describe(all[0]), all[:1]
}

// stillOpen follows an empty period: a time in the question may only tell
// when the person writes, and what is broken now must not stay hidden.
func (q asked) stillOpen() string {
	open := q.open()
	switch len(open) {
	case 0:
		return ""
	case 1:
		return " Open now: " + q.list(open)
	}
	return " Now " + q.listOpen(open)
}

// inPeriod is the issues that were open during the period.
func (q asked) inPeriod() (string, []incident.Incident) {
	name := periodWords(q.period, q.zone)
	from := q.now.Add(-incident.DefaultRemember)
	if q.period.To.Before(from) {
		return "kwatch keeps 7 days of issues, so it has nothing for " +
			name + ".", nil
	}
	found := q.recorded()
	note := q.watched(q.period.From)
	if note == "" && q.period.From.Before(from) {
		note = " kwatch keeps only 7 days of issues."
	}
	switch len(found) {
	case 0:
		return "kwatch holds no issue for " + q.subject.label() + " " +
			name + "." + note + q.stillOpen(), q.open()
	case 1:
		return q.describe(found[0]) + note, found
	}
	return plural(len(found), "issues") + " " + name + ": " +
		q.list(found) + note, found
}
