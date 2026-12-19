package incident

import (
	"slices"
	"strconv"
	"time"
)

// An incident that keeps coming back stops alerting the same way. A
// return is told as "failing again" and each recovery as "healthy
// again", and a failure that comes back every 40 minutes, too slowly to
// flap (FlapWindow), says both over and over. The third told return in
// a run of returns (FlapCycles, counted inside RepageWindow of each
// other as RepeatCount is) is the last one that alerts on its own:
//
//   - It is told once, in the thread: "keeps coming back: 3rd time in
//     2h. kwatch posts news in this thread and lists it in the digest"
//     (Decision.KeepsComingBack).
//   - The incident falls to the digest tier, like one whose failures
//     only wait for the digest (reassess). Each later return is still a
//     short update in that thread, "failing again: 4th time in 2h",
//     sent at the digest tier: no new root message, no page, no mention
//     and no browser push at the default level. The digest lists it too,
//     as "keeps coming back: 4 times in 2h". A new cause is told in
//     the thread as before.
//   - It resolves only after ReopenWindow of health (recurringHold),
//     the longest a return still counts as the same outage. A return
//     inside that hold continues the incident, and recurringReturn
//     still says so.
//
// This reads returns that happened; it predicts nothing. A return with
// another failure mode, or a failure worse than a notification (a page,
// lost traffic), is not held down (recurringLow) and alerts as any
// incident does. An incident that holds a page is left alone: its
// returns are already held at notify and it pages at most once more
// (pagesFlapper).

// recurringHold is how long a recurring incident must stay healthy
// before it resolves: twice the longest hold of a flapper, never more
// than ReopenWindow, the longest a return still counts as the same
// outage. With the default MaxHold that is ReopenWindow.
func (m *Manager) recurringHold() time.Duration {
	return min(2*m.cfg.MaxHold, ReopenWindow)
}

// returnHold is how long a notification that came back soon after a
// told resolve (returnedSoon) waits before it says "healthy again": as
// long as a recurring incident, so a failure that returns every 25 to
// 40 minutes continues its incident and the thread never hears
// "healthy again" just before it fails. A page, or a notification whose
// page is held, waits MaxHold: whoever was paged hears the recovery
// sooner, as a recurring incident leaves a page alone.
func (m *Manager) returnHold(p *Incident) time.Duration {
	if p.Tier != Notify || p.Delivery.PageHeld() {
		return m.cfg.MaxHold
	}
	return m.recurringHold()
}

// markRecurring turns a notification whose return is about to be told,
// the RepeatCount-th time in its run, into a recurring incident, and
// says why in its timeline. It is decided when the update is, with the
// members back, so that a configured severity override sees them. A
// held page, an incident already at the digest tier or one whose tier
// an override fixes is left as it is.
func (m *Manager) markRecurring(p *Incident, now time.Time) {
	if m.cfg.NoFlapping || p.Delivery.recurring ||
		p.RepeatCount < m.cfg.FlapCycles || p.Tier != Notify ||
		p.Delivery.PageHeld() || m.override.apply(p, Digest) != Digest {
		return
	}
	p.Delivery.MarkRecurring()
	p.Delivery.MarkDemoted()
	m.setTier(p, Digest, now, "keeps coming back")
	p.note(now, "keeps coming back: waits for the digest")
	logLifecycle(p, "recurring", "incident keeps coming back",
		"times", p.RepeatCount)
}

// recurringLow reports a recurring incident whose failures are still the
// ones that came back. tierWhy asks only after the page rules did not
// apply, so a failure worse than a notification is never held here.
func recurringLow(p *Incident) bool {
	if !p.Delivery.recurring || p.trafficLost || p.servingDown ||
		p.criticalRoot() {
		return false
	}
	last := len(p.History) - 1
	if last < 0 || p.Mode == "" {
		return true
	}
	o := p.History[last]
	return o.Mode == "" || o.Mode == p.Mode ||
		slices.Contains(o.Modes, p.Mode)
}

// sayRecurring marks the decision of the first update after the
// incident became recurring: the one message that tells the thread.
func (p *Incident) sayRecurring(d *Decision) {
	if p.Delivery.recurring && !p.Delivery.recurringSaid {
		p.Delivery.recurringSaid = true
		d.KeepsComingBack = true
	}
}

// recurringReturn is the update of a recurring incident that failed
// again inside its hold, before it resolved: the thread must hear every
// return, so it says "failing again" in the thread, at the digest tier.
// Nothing else changes: the incident stays open and its hold restarts
// when the failures end. An incident that is not recurring says nothing
// here, as before.
func (m *Manager) recurringReturn(
	p *Incident, now time.Time,
) (Decision, bool) {
	if !p.Delivery.recurring {
		return Decision{}, false
	}
	p.RepeatCount++
	p.note(now, repeatNote(p.RepeatCount, RecurringWindow(*p, now)))
	return m.decide(p, Update, ReasonFailingAgain), true
}

// holdReturn is the decision of an incident that failed again inside
// its resolve hold. A recurring incident tells every return
// (recurringReturn). Any other is silent while the same failure comes
// back, since the thread's last word is still that it fails, but for
// the daily digest line of such returns (heldReturn). One that
// already came back after a told resolve (RepeatCount), and so waits the
// longer hold of returnHold, tells a return that fails another way than
// people were last told: that is news, as a "failing again" after a
// resolve would be. Before that, a new failure is news of an open
// incident, told as any is.
func (m *Manager) holdReturn(p *Incident, now time.Time) (Decision, bool) {
	if p.Delivery.recurring {
		return m.recurringReturn(p, now)
	}
	if p.RepeatCount == 0 || !failsAnotherWay(p) {
		return m.heldReturn(p, now)
	}
	p.RepeatCount++
	p.note(now, repeatNote(p.RepeatCount, RecurringWindow(*p, now)))
	return m.decide(p, Update, ReasonFailingAgain), true
}

// failsAnotherWay reports an incident with a failure whose reason none
// of the findings of its latest decision had. The latest decision is
// not persisted: after a restart nothing counts as another way.
func failsAnotherWay(p *Incident) bool {
	if len(p.decided) == 0 {
		return false
	}
	told := make(map[string]bool, len(p.decided))
	for key := range p.decided {
		told[key.Reason] = true
	}
	for key, member := range p.Members {
		if !member.Advisory && !told[key.Reason] {
			return true
		}
	}
	return false
}

// RecurringWindow is the window the count of a recurring incident's
// returns is told in at now: RepageWindow, or the time since the first
// return of its run, in whole hours, when that is longer. Returns inside
// its hold are not occurrences of their own, so RepeatWindow, which
// ends at the opening, would leave them out.
func RecurringWindow(p Incident, now time.Time) time.Duration {
	_, first := repeatRun(&p, p.Opened)
	span := now.Sub(first)
	if span <= RepageWindow {
		return RepageWindow
	}
	return (span + time.Hour - 1) / time.Hour * time.Hour
}

// RecurringReturn reports the update of a return of an incident that
// keeps coming back: the thread hears it and the digest lists it.
func (d Decision) RecurringReturn() bool {
	return d.Reason == ReasonFailingAgain && d.Recurring
}

// RepeatTimes words the count of a recurring incident's returns in a
// digest line: "4 times in 2h". RepeatPhrase words the count of one
// return.
func RepeatTimes(times int, window time.Duration) string {
	return strconv.Itoa(times) + " times in " + windowText(window)
}
