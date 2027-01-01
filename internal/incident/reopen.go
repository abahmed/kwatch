package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// ReasonFailingAgain is the audit reason of the update that tells an
// announced incident re-opened within ReopenWindow of its resolve.
const ReasonFailingAgain Reason = "failing again"

// reopenable reports whether the resolved incident p is the announced
// incident that a failure of the same root and mode just continued: it
// notified or paged, it was told about, it ended on its own less than
// ReopenWindow ago. Such an outage is flapping, so it comes back as the
// same incident, and not as a new one with a new thread and, for a
// page, a new paging alert. A finding with no
// mode, or an incident without one, matches any mode. One closed
// quietly told no end, so its return is not "failing again".
func reopenable(
	p *Incident, now time.Time, mode detection.Mode,
) bool {
	return p.State == Resolved && !p.quiet && p.CanReopen() &&
		now.Sub(p.Resolved) <= ReopenWindow &&
		p.hasMode(mode)
}

// CanReopen reports whether a failure within ReopenWindow of this
// incident's resolve would continue it: people were told about it (an
// announcement that was only decided, held and dropped, or out of scope
// does not count), it notified, paged or was listed by a digest, and it
// was not superseded. The resolve message carries
// ReopenWindow when this holds, so chat threads stay open for the reopen.
func (p Incident) CanReopen() bool {
	return p.SupersededBy == "" && p.ThreadKept() > 0
}

// reopen makes the resolved incident p live again under the same ID and
// alert key. A page notifies instead of paging again and keeps its
// reminders; a notification stays one. One update, "failing again", is
// sent once the members settled (see reopenUpdate). The flap bookkeeping
// is the same as for a recurrence: cycles and occurrences carry on, so
// the hold still grows.
func (m *Manager) reopen(p *Incident, now time.Time) {
	m.dropResolved(p.ID, p.Root.String())
	p.History = appendHistory(p.History, occurrenceOf(p))
	p.Cycles = recent(p.Cycles, now, m.cfg.FlapWindow)
	if now.Sub(p.Resolved) <= m.cfg.FlapWindow &&
		!m.crashLoopReturn(p, p.Resolved, now) {
		p.Cycles = append(p.Cycles, now)
	}
	p.Occurrences = appendOccurrence(p.Occurrences, now)
	times := repeatTimes(p, now)
	if isPage(p) {
		p.Delivery.HoldAtNotify()
	}
	p.keepFirstOpened()
	p.State, p.Opened, p.Announced = Open, now, now
	p.Resolved, p.RecoveringSince, p.Reminded = time.Time{}, time.Time{},
		time.Time{}
	p.Reminders = 0
	p.Fix, p.FixedBy, p.Recovery = "", nil, Recovery{}
	// A fix attempt of the earlier occurrence says nothing about this one.
	p.Attempt, p.attemptSeen, p.attemptLate = nil, nil, false
	p.forgetFailures()
	p.Pending.markCarried()
	if p.Tier != Digest {
		// A digest incident stays one: its return is a line in the next
		// digest, not an interruption.
		m.setTier(p, Notify, now, "reopened")
	}
	p.Pending.ScheduleReopenUpdate(now)
	p.RepeatCount = times
	p.note(now, repeatNote(times, RepeatWindow(*p, now)))
	logLifecycle(p, "reopen", "incident reopened", "times", times)
	m.noteReopened(p, now)
	if m.flaps(len(p.Cycles)) {
		p.State = Flapping
	}
	m.changed[p.ID] = true
}

// reopenUpdate sends the "failing again" update of a reopened incident
// once its members had ReviseSettle to arrive, so one message carries
// them all; until then the incident says nothing else. It is sent even
// while the incident flaps: the thread must say the outage is back.
func (m *Manager) reopenUpdate(p *Incident, now time.Time) (Decision, bool) {
	if !p.Pending.DueReopenUpdate(now, m.cfg.ReviseSettle) {
		return Decision{}, false
	}
	// The update says where a failure that never stopped was.
	from := p.Pending.leftFrom
	p.Pending.ClearReopen()
	m.markRecurring(p, now)
	d := m.decide(p, Update, ReasonFailingAgain)
	// It names the cause as it is now: that is no news a moment later.
	p.Pending.ClearRevised()
	p.sayRecurring(&d)
	d.Incident.Pending.leftFrom = from
	return d, true
}

// closeUnheardReopen resolves a reopened incident that recovered before
// its "failing again" update went out. The thread's last word is still
// the first resolve, so a second one would only repeat it: the incident
// closes without a decision. It keeps its history and can reopen again.
func (m *Manager) closeUnheardReopen(p *Incident, now time.Time) {
	p.State, p.Resolved = Resolved, now
	p.clearReturns()
	p.Pending.ClearReopen()
	p.Pending.ClearRevised()
	p.Fix = fixOf(m.model, p, now)
	p.note(now, "resolved: "+string(ReasonReopenedUnheard))
	m.noteClosed(p, now, ReasonReopenedUnheard)
}

// reopenPending reports a reopened incident whose update is still due.
// A reopen that recovered first keeps it: the thread's last word is the
// old resolve, so the update goes out when the failure returns. It waits
// until the incident is Open again, so the update describes an open
// incident and the next tick sees no change.
func (m *Manager) reopenPending(p *Incident) bool {
	return p.Pending.ReopenOwed() && len(p.Members) > 0 &&
		wasAnnounced(p) && p.State != Recovering
}

// incident returns the live incident for root, opening a new one when
// there is none.
func (m *Manager) incident(
	now time.Time, root inventory.EntityID, s detection.Finding,
) *Incident {
	previous := m.lookup(root)
	if previous != nil && (previous.State != Resolved ||
		m.reclaims(now, previous, s)) {
		return previous
	}
	if previous == nil {
		// The incident that last failed here may have moved away
		// with a revised cause: the return finds it all the same.
		previous = m.pastRootIncident(root)
		if m.returnsHere(now, previous, s, root) {
			return previous
		}
	}
	if previous != nil && previous.Root == root &&
		reopenable(previous, now, s.Mode) &&
		!m.reopenRefused(now, previous, s, root) {
		m.reopen(previous, now)
		return previous
	}
	if previous != nil && previous.Root == root &&
		m.revivable(previous, now) {
		m.revive(previous, now)
		// Logged like a new open: the line before it said this
		// incident resolved, and its first message may follow.
		m.fresh = append(m.fresh,
			freshIncident{id: previous.ID, reason: s.Reason})
		return previous
	}
	p := &Incident{
		ID: m.newID(now), Root: root, State: Settling, Opened: now,
		Members:     make(map[detection.Key]detection.Finding),
		Occurrences: []time.Time{now},
	}
	if previous != nil {
		m.recur(p, previous, now)
	}
	m.incidents[p.ID] = p
	m.index(p)
	m.noteOpened(p.ID)
	m.fresh = append(m.fresh, freshIncident{id: p.ID, reason: s.Reason})
	return p
}

// recur links a new incident to the resolved incident of the same root
// and carries its history over, so flapping and daily routines are still
// recognised. A recurrence within FlapWindow of the resolve counts as a
// cycle, so an incident that stays healthy longer than its hold between
// failures still doubles its hold and flaps.
func (m *Manager) recur(p, previous *Incident, now time.Time) {
	p.Previous = previous.ID
	carryRoots(p, previous)
	p.inheritStaleAcks(previous)
	m.indexPastRoots(p)
	p.Cycles = recent(previous.Cycles, now, m.cfg.FlapWindow)
	if now.Sub(previous.Resolved) <= m.cfg.FlapWindow &&
		!m.crashLoopReturn(previous, previous.Resolved, now) {
		p.Cycles = append(p.Cycles, now)
	}
	p.Occurrences = appendOccurrence(previous.Occurrences, now)
	if previous.SupersededBy == "" {
		p.History = appendHistory(previous.History, occurrenceOf(previous))
	}
	// The note names when, not the predecessor's ID: the predecessor is
	// forgotten below, and a link to it would lead nowhere.
	p.note(now, againNote(p.TimesThisWeek(now), lastTimeAt(previous)))
	// The recurrence carries everything the predecessor knew, so keeping
	// the predecessor would only grow memory with every blip.
	m.forget(previous)
}
