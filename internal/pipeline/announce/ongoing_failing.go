package announce

import (
	"maps"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification/compose"
)

// A notification that stays failing (a crash loop at startup nobody
// fixed) is told once, then reminded only after incident.RemindEvery:
// the days between are silent, and people may think it was fixed. The
// digest lists each such incident as one line a day, in its reminder
// wording ("mailer in shop is still failing, for three days now"),
// next to the ongoing digest-tier problems and capped with them. The
// line never interrupts: it is a digest line at info. It is for open,
// unacknowledged notifications that people were told about at least a
// day ago, that nothing told since, and that the scope still wants (a
// silence or a maintenance window quiets it). A page has reminders of
// its own, and a failure that keeps coming back inside its hold has
// its daily count (held_returns.go): neither is listed here.
//
// The line rides along a digest that goes out anyway. When no digest
// is pending as one falls due, it opens the digest window itself, at
// most once in FailingAfter: a quiet cluster still hears of it. Both
// limits are rolling intervals, not calendar days, and the window opens
// at the moment it falls due, so what is said depends only on when
// things happened.

// FailingAfter is how long after people were last told of a failing
// notification its daily digest line starts, how long after a line the
// next one may be listed, and how long after the collector opened a
// window for such lines it may open another.
const FailingAfter = incident.DigestReportEvery

// failingProblems are the notifications to list as still failing in
// the digest being written: due, and not listed in the last
// FailingAfter.
func (c *Collector) failingProblems(now time.Time) []ongoingItem {
	var out []ongoingItem
	for _, p := range c.failingNow(now) {
		out = append(out, ongoingItem{p: p, Ongoing: compose.Ongoing{
			Root: p.Root, Since: compose.StartedAt(p),
			Title: c.env.Messages.OngoingTitle(p, c.kindNames(p),
				now)}})
	}
	slices.SortStableFunc(out, func(a, b ongoingItem) int {
		return a.Since.Compare(b.Since)
	})
	return out
}

// failingNow are the notifications due a still-failing line that no
// digest listed in the last FailingAfter.
func (c *Collector) failingNow(now time.Time) []incident.Incident {
	m := c.env.Incidents
	if m == nil || m.RemindersOff() || m.InRestoreWindow(now) {
		return nil
	}
	var out []incident.Incident
	for _, p := range m.Incidents() {
		if at, ok := c.failingAt(p); ok && !now.Before(at) {
			out = append(out, p)
		}
	}
	return out
}

// failingAt is when p falls due a still-failing line: FailingAfter
// after people were last told of it and after a digest last listed it
// so. ok is false for an incident that never is: one not an announced
// notification that reached people (out of scope), not open and
// failing, acknowledged, unwanted by the scope or that the pending
// digest lists already. One that keeps coming back in its thread
// (recurring) is told on each return there, one with a count of
// returns has its own daily line, and a page lowered for being
// unchanged keeps the weekly reminders of a page.
func (c *Collector) failingAt(p incident.Incident) (time.Time, bool) {
	if p.Tier != incident.Notify || !stillFailing(p) || p.Ack != nil ||
		p.Scope == incident.ScopeOut || p.Delivery.Recurring() ||
		p.EasedUnchanged() {
		return time.Time{}, false
	}
	if times, _ := p.HeldReturns(); times > 0 {
		return time.Time{}, false
	}
	told := p.Announced
	if p.Reminded.After(told) {
		told = p.Reminded
	}
	if told.IsZero() || indexOfIncident(c.Low.Opened, p.ID) >= 0 ||
		indexOfIncident(c.Low.Resolved, p.ID) >= 0 ||
		(c.env.Scope != nil && !c.env.Scope(p)) {
		return time.Time{}, false
	}
	at := told.Add(FailingAfter)
	if listed, ok := c.failingShown[p.ID]; ok {
		at = latest(at, listed.Add(FailingAfter))
	}
	return at, true
}

// latest is the later of a and b.
func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// failingOpenAt is when the collector may open a window for the
// still-failing lines: when the first falls due, and FailingAfter after
// it last opened one. Zero when none ever falls due.
func (c *Collector) failingOpenAt() time.Time {
	m := c.env.Incidents
	if m == nil || m.RemindersOff() {
		return time.Time{}
	}
	var first time.Time
	for _, p := range m.Incidents() {
		if at, ok := c.failingAt(p); ok &&
			(first.IsZero() || at.Before(first)) {
			first = at
		}
	}
	if first.IsZero() || c.failingWoke.IsZero() {
		return first
	}
	return latest(first, c.failingWoke.Add(FailingAfter))
}

// noteFailing opens the digest window for the still-failing lines when
// none is pending, at the moment it may open (failingOpenAt), not when
// the loop happens to run: what is said depends only on when things
// happened. It looks every ongoingCheckEvery, and at that moment
// (NextFailing). A window due long before it looked, as after a
// restart, opens now.
func (c *Collector) noteFailing(now time.Time) {
	if !c.Low.Since.IsZero() {
		return
	}
	if now.Sub(c.failingChecked) < ongoingCheckEvery &&
		(c.failingNext.IsZero() || now.Before(c.failingNext)) {
		return
	}
	c.failingChecked = now
	open := c.failingOpenAt()
	// A deadline is only ever ahead: one already past that cannot open
	// (inside the restore grace) would wake the loop at once, over and
	// over. The checks every ongoingCheckEvery look again.
	c.failingNext = time.Time{}
	if open.After(now) {
		c.failingNext = open
	}
	if open.IsZero() || now.Before(open) || len(c.failingNow(now)) == 0 {
		return
	}
	if now.Sub(open) > ongoingCheckEvery {
		open = now
	}
	c.Low.Since, c.failingWoke = open, open
}

// NextFailing is when the collector next looks at the still-failing
// lines to open a window for them, or zero when it has nothing to wait
// for: a pending digest carries them.
func (c *Collector) NextFailing() time.Time {
	if !c.Low.Since.IsZero() {
		return time.Time{}
	}
	return c.failingNext
}

// markFailingShown remembers when a digest listed each incident as
// still failing; records older than FailingAfter limit nothing and are
// dropped.
func (c *Collector) markFailingShown(items []ongoingItem, now time.Time) {
	for id, at := range c.failingShown {
		if now.Sub(at) >= FailingAfter {
			delete(c.failingShown, id)
		}
	}
	if len(items) > 0 && c.failingShown == nil {
		c.failingShown = map[string]time.Time{}
	}
	for _, item := range items {
		c.failingShown[item.p.ID] = now
	}
}

// failingLines is the record of the recent still-failing lines, in ID
// order, for the saved digest state.
func (c *Collector) failingLines() []FailingLine {
	var out []FailingLine
	for _, id := range slices.Sorted(maps.Keys(c.failingShown)) {
		out = append(out, FailingLine{ID: id, At: c.failingShown[id]})
	}
	return out
}

// restoreFailing reads the record back after a restart.
func (c *Collector) restoreFailing(state DigestState) {
	c.failingWoke = state.FailingWoke
	if len(state.Failing) == 0 {
		return
	}
	c.failingShown = map[string]time.Time{}
	for _, l := range state.Failing {
		c.failingShown[l.ID] = l.At
	}
}
