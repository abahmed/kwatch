package dashboard

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/question"
	"github.com/abahmed/kwatch/internal/release"
)

// releases are the subject's releases in the period, newest first.
func (q asked) releases(book release.Book) []release.Record {
	var model inventory.Reader
	if m := q.s.sources.model.Load(); m != nil {
		model = *m
	}
	covers := q.s.opts.Scope.over(model)
	var out []release.Record
	for _, r := range book.Records {
		switch {
		case !covers(r.Namespace),
			q.subject.namespace != "" && r.Namespace != q.subject.namespace,
			q.subject.name != "" && r.Name != q.subject.name,
			q.period.Kind == question.PeriodDated &&
				(r.At.Before(q.period.From) || !r.At.Before(q.period.To)):
			continue
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b release.Record) int {
		return b.At.Compare(a.At)
	})
	return out
}

func (q asked) releaseText(r release.Record) string {
	text := r.Kind + " " + r.Namespace + "/" + r.Name + " at " +
		q.when(r.At)
	if len(r.Images) > 0 {
		text += strings.TrimSuffix(releaseWhat(r), ".")
	} else if len(r.Changed) > 0 {
		text += " (" + strings.Join(r.Changed, ", ") + ")"
	}
	return text + ", " + string(r.Verdict)
}

// changes is the latest release, or those of the period; for a named
// workload without one, the latest change the inventory saw.
func (q asked) changes() (string, []incident.Incident) {
	book, ok := q.s.releaseBookSnapshot()
	if !ok {
		return "kwatch has not read the releases yet.", nil
	}
	found := q.releases(book)
	name, shown := "", 1
	if q.period.Kind == question.PeriodDated {
		name, shown = " "+periodWords(q.period, q.zone), 3
	}
	if len(found) == 0 {
		if text := q.lastChange(); text != "" {
			return text, nil
		}
		of := " of " + q.subject.label()
		if q.subject.whole() {
			of = ""
		}
		return "kwatch saw no release" + of + name +
			". It keeps releases for 7 days." + q.watched(q.period.From), nil
	}
	var parts []string
	var caused []incident.Incident
	for _, r := range found[:min(len(found), shown)] {
		parts = append(parts, q.releaseText(r))
		if p := q.v.Incident(r.Incident); p != nil {
			caused = append(caused, *p)
		}
	}
	text := "Latest release: "
	if name != "" {
		text = plural(len(found), "releases") + name + ": "
		if len(found) == 1 {
			text = "One release" + name + ": "
		}
	}
	text += strings.Join(parts, "; ")
	if more := len(found) - shown; name != "" && more > 0 {
		text += "; and " + plural(more, "more")
	}
	return sentence(text), caused
}

// lastChange is the newest change of the named objects, "" without one.
func (q asked) lastChange() string {
	m := q.s.sources.model.Load()
	if m == nil || len(q.subject.ids) == 0 {
		return ""
	}
	since := q.now.Add(-incident.DefaultRemember)
	until := q.now.Add(time.Second)
	if q.period.Kind == question.PeriodDated {
		since, until = q.period.From, q.period.To
	}
	var last inventory.Change
	for _, id := range q.subject.ids {
		for _, c := range (*m).Changes(id, since) {
			if !c.Created && c.At.Before(until) && c.At.After(last.At) {
				last = c
			}
		}
	}
	if last.At.IsZero() {
		return ""
	}
	item := toChangeItem(last, time.Time{})
	return sentence("Latest change: " + item.Kind + " " + item.Name +
		" at " + q.when(item.At) + ": " + item.Summary)
}
