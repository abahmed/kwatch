package announce

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification/compose"
)

// A failure that keeps coming back costs the digest about one line a
// day, whatever its rhythm: a return listed in the last day rides along
// (keepsComing), and an open notification that keeps failing again
// inside its hold is counted once a day (listReturns).

// keepsComing reports an incident whose failure keeps coming back and
// that a digest listed in the last DigestReportEvery (see
// incident.DigestWorthy). Its announcement, or its "failing again",
// waits in the digest without opening a window (rides): it rides along
// a digest that goes out anyway, and opens one itself only once a day
// has passed since its failure was last listed (wakeRiders), so a
// failure back every two hours is one line a day, not one digest per
// return. Its resolve is one terse line in the next digest, which it does not
// open either.
func keepsComing(p incident.Incident, now time.Time) bool {
	return len(p.History) > 0 && !incident.DigestWorthy(p, now)
}

// rides reports a pending entry that does not open the digest window
// on its own: an announcement or a return of a failure that keeps
// coming back (keepsComing). A reminder is told when it is due.
func rides(d incident.Decision, now time.Time) bool {
	return d.Reason != incident.ReasonReminder &&
		keepsComing(d.Incident, now)
}

// wakeRiders opens the digest window for a pending return of a failure
// that keeps coming back once it is worth a line again (keepsComing).
// Every other entry opened the window when it arrived.
func (c *Collector) wakeRiders(now time.Time) {
	g := &c.Low
	if !g.Since.IsZero() {
		return
	}
	for _, d := range g.Opened {
		if !rides(d, now) {
			g.Since = now
			return
		}
	}
}

// listReturns puts the daily count of the returns of a louder incident
// inside its hold (incident.ReasonStillReturning) in the digest, in
// place of an earlier count still pending. It is a line only: the
// incident keeps its own thread.
func (c *Collector) listReturns(
	g *LowDigest, i int, d incident.Decision, now time.Time,
) {
	if i >= 0 {
		g.Opened[i] = d
	} else {
		g.Opened = append(g.Opened, d)
	}
	if g.Since.IsZero() {
		g.Since = c.windowStart(now, d)
	}
}

// dropReturnsLine takes the pending daily count of an incident out of
// the digest when any other decision of it arrives, and returns where
// the incident's entry now is (-1: none). Whatever that decision is (a
// resolve or a new cause told in the thread, a rise, a lower tier that
// lists it as ongoing), the count is stale: a digest must not say a
// resolved incident keeps coming back.
func dropReturnsLine(g *LowDigest, i int) int {
	if i < 0 || g.Opened[i].Reason != incident.ReasonStillReturning {
		return i
	}
	g.Opened = append(g.Opened[:i], g.Opened[i+1:]...)
	return -1
}

// markOpenedSent records that a digest listed the opened entries. The
// count of returns of a louder incident does not make it listed: its
// own thread introduced it.
func (c *Collector) markOpenedSent(opened []incident.Decision, now time.Time) {
	for _, d := range opened {
		c.env.Incidents.ReleaseAnnouncement(d.Incident.ID)
		c.env.Incidents.RecordDigested(d.Incident.ID, now)
		if d.Reason != incident.ReasonStillReturning {
			c.markListed(d.Incident.ID)
		}
		c.markSeen(d.Incident)
		c.markShown(ongoingItem{p: d.Incident,
			Ongoing: compose.Ongoing{
				Since: compose.StartedAt(d.Incident)}}, now)
	}
}
