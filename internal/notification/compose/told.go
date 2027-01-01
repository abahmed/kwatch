package compose

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// toldState is how the members stood when the last delivered message
// went out: for each object, the timeline texts of its failures that
// were active then.
type toldState map[inventory.EntityID][]string

// toldFailures reads the timeline entries the last delivered message
// covered: a failure that joined and did not recover before it was told.
// The newest entry of a text is never folded away (trimTimeline), so the
// last one read is how it stood; a new entry folded over covered ones
// (Repeats) was told too.
func toldFailures(p incident.Incident) toldState {
	told := toldState{}
	for _, e := range toldEvents(p) {
		if e.Entity == nil {
			continue
		}
		if text, ok := strings.CutPrefix(e.Text,
			incident.RecoveredPrefix); ok {
			told.drop(*e.Entity, text)
			continue
		}
		told.add(*e.Entity, e.Text)
	}
	for _, e := range newEvents(p) {
		if e.Entity != nil && e.Repeats > 0 &&
			!strings.HasPrefix(e.Text, incident.RecoveredPrefix) {
			told.add(*e.Entity, e.Text)
		}
	}
	return told
}

// toldEvents are the timeline entries the last delivered message
// covered (newEvents are the rest).
func toldEvents(p incident.Incident) []incident.Event {
	return p.Timeline[:len(p.Timeline)-len(newEvents(p))]
}

func (t toldState) add(id inventory.EntityID, text string) {
	if !slices.Contains(t[id], text) {
		t[id] = append(t[id], text)
	}
}

// drop removes the failure a recovery ends. The recovery says the
// summary alone; the joining entry may add a probe's words after it.
func (t toldState) drop(id inventory.EntityID, recovered string) {
	summary, _ := splitSubject(recovered)
	t[id] = slices.DeleteFunc(t[id], func(text string) bool {
		return saysSummary(text, summary)
	})
	if len(t[id]) == 0 {
		delete(t, id)
	}
}

// toldAs reports a told failure of id with this summary.
func (t toldState) toldAs(id inventory.EntityID, summary string) bool {
	return slices.ContainsFunc(t[id], func(text string) bool {
		return saysSummary(text, summary)
	})
}

// crashing reports a told failure of id that says it crashes.
func (t toldState) crashing(id inventory.EntityID) bool {
	return slices.ContainsFunc(t[id], crashWords.MatchString)
}

// still reports a failure of id that the last message told as it stands
// now: the same summary, or a crash told as a crash. A member that came
// back with it between two messages is no news to the thread, nor is a
// workload whose summary restates what was told of its pods or
// containers.
func (t toldState) still(id inventory.EntityID, summary string) bool {
	return t.toldAs(id, summary) ||
		(t.crashing(id) && crashWords.MatchString(summary)) ||
		t.restated(id, summary)
}

// restated reports a workload whose summary says again what the last
// message told of one of its pods or containers: the same words, or a
// crash told as a crash. A change of its own, such as no ready
// replicas left, is news.
func (t toldState) restated(w inventory.EntityID, summary string) bool {
	crash := crashWords.MatchString(summary)
	return slices.ContainsFunc(t.ownedBy(w),
		func(id inventory.EntityID) bool {
			return t.toldAs(id, summary) || crash && t.crashing(id)
		})
}

// ownedBy lists the told pods and containers that workload w runs.
func (t toldState) ownedBy(w inventory.EntityID) []inventory.EntityID {
	if !incident.IsWorkload(w.Kind) {
		return nil
	}
	owner := []inventory.EntityID{w}
	var out []inventory.EntityID
	for id := range t {
		if _, ok := ownerIn(owner, id); ok {
			out = append(out, id)
		}
	}
	return out
}

// saysSummary reports a member's timeline text that states summary.
func saysSummary(text, summary string) bool {
	joined, _ := splitSubject(text)
	return joined == summary || strings.HasPrefix(joined, summary+": ")
}

// crashWords match a member's summary that says it crashes: it exits,
// restarts or is killed over and over.
var crashWords = regexp.MustCompile(`(?i)keeps crashing|crash.?loop|` +
	`keeps restarting|exited with code|killed for`)
