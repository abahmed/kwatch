package incident

import "time"

// A notification whose failure keeps coming back inside its resolve
// hold (returnedSoon) never resolves, so each return continues it
// without a word: after the first day nothing more is said, and people
// who heard of it may think it was fixed. Each such return is counted
// (Marks.Returns), and once the count has run for ChronicRemindEvery
// it is told as one digest line, never in the thread and never as an
// alert: "api in shop keeps coming back: 90 times in 24h"
// (ReasonStillReturning). The count then starts over with the next
// return. This reads returns that happened; it predicts nothing. A
// resolve clears the count. A digest-tier incident is listed by the
// digest as an ongoing problem already, so it is left alone.

// ReasonStillReturning is the audit reason of the daily digest line of
// an open incident whose failure keeps coming back inside its hold.
const ReasonStillReturning Reason = "still coming back"

// heldReturn counts a return of p inside its resolve hold, and decides
// the daily digest line once it is due. A return of an incident that
// already came back (RepeatCount) is a real failure too: it counts in
// the "Nth time" the next told return says, so after three silent
// returns that one is the 6th time, not the 3rd.
func (m *Manager) heldReturn(p *Incident, now time.Time) (Decision, bool) {
	if p.RepeatCount > 0 {
		p.RepeatCount++
	}
	if !p.marks.ReturnsSaid.Before(p.marks.ReturnsSince) {
		// The line of the last count went out: a new count starts.
		p.marks.Returns, p.marks.ReturnsSince = 0, now
	}
	p.marks.Returns++
	if !m.returnsDue(p, now) {
		return Decision{}, false
	}
	p.marks.ReturnsSaid = now
	return m.returnsLine(p), true
}

// returnsLine is the daily digest line of the returns of p. It is a
// count, not a telling of p as it is now: nothing records it as told
// (no fingerprint, cause, tier or route), so news waiting on the same
// tick (a new cause, a worse stage, a higher tier) is still told on the
// next one.
func (m *Manager) returnsLine(p *Incident) Decision {
	p.Owner = m.ownerOf(p)
	p.Owners, p.Spaces = m.reachOf(p)
	p.Revision++
	return Decision{Action: Update, Incident: p.Snapshot(),
		Reason: ReasonStillReturning}
}

// returnsDue reports a told notification whose returns have been
// counted for ChronicRemindEvery, when reminders are wanted at all.
func (m *Manager) returnsDue(p *Incident, now time.Time) bool {
	if p.Tier == Digest || !p.sent.told || m.remindQuiet(p, now) {
		return false
	}
	return now.Sub(p.marks.ReturnsSince) >= ChronicRemindEvery
}

// clearReturns forgets the count of returns: the incident resolved.
func (p *Incident) clearReturns() {
	p.marks.Returns = 0
	p.marks.ReturnsSince, p.marks.ReturnsSaid = time.Time{}, time.Time{}
}

// HeldReturns is how many times the failure of p came back inside its
// hold in the count its latest digest line told, and the window of that
// count in whole hours: "90 times in 24h".
func (p Incident) HeldReturns() (int, time.Duration) {
	end := p.marks.ReturnsSaid
	if end.Before(p.marks.ReturnsSince) {
		end = p.marks.ReturnsSince
	}
	span := end.Sub(p.marks.ReturnsSince)
	return p.marks.Returns, roundUpHours(span)
}

// WithHeldReturns is p with the count of returns its digest line told
// (HeldReturns): times in window. The digest state keeps that count,
// since the incident starts a new one with its next return.
func (p Incident) WithHeldReturns(
	times int, window time.Duration,
) Incident {
	said := p.marks.ReturnsSaid
	p.marks.Returns, p.marks.ReturnsSaid = times, said
	p.marks.ReturnsSince = said.Add(-window)
	return p
}

// roundUpHours rounds d up to whole hours, one hour at least.
func roundUpHours(d time.Duration) time.Duration {
	return max(time.Hour, (d+time.Hour-1)/time.Hour*time.Hour)
}
