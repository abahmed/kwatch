package announce

import (
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification/compose"
)

// OngoingEvery is how soon a digest-tier problem that came back since
// its last listing, and changed since a digest listed it in full, is
// worth a digest of its own. Any digest that goes out anyway lists
// every ongoing problem; this only keeps one that nothing else reports
// from being forgotten for good. An unchanged one waits a day
// (ongoingDue).
const OngoingEvery = 6 * time.Hour

// ongoingCheckEvery is how often the open incidents are looked at for a
// problem that came back since its last digest.
const ongoingCheckEvery = 5 * time.Minute

// ongoingItem is an ongoing problem and the incident behind it.
type ongoingItem struct {
	p incident.Incident
	compose.Ongoing
}

// ongoingProblems are the digest-tier incidents an earlier digest listed
// that are still open and that the digest being written does not list
// already, oldest first by when the problem began.
func (c *Collector) ongoingProblems(now time.Time) []ongoingItem {
	var out []ongoingItem
	for _, p := range c.openListed() {
		if indexOfIncident(c.Low.Opened, p.ID) >= 0 ||
			indexOfIncident(c.Low.Resolved, p.ID) >= 0 {
			continue
		}
		out = append(out, ongoingItem{p: p, Ongoing: compose.Ongoing{
			Root: p.Root, Since: compose.StartedAt(p),
			Title: c.env.Messages.OngoingTitle(p, c.kindNames(p),
				now),
			Leftover: compose.LeftoverReason(p),
			Standing: compose.IsStanding(p)}})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Since.Before(out[j].Since)
	})
	return out
}

// kindNames is env.KindNames, or nil without one.
func (c *Collector) kindNames(
	p incident.Incident,
) map[inventory.Kind]string {
	if c.env.KindNames == nil {
		return nil
	}
	return c.env.KindNames(p)
}

// current gives each digest entry the findings its incident holds when
// the digest is written. A finding reworded or recounted after the entry
// was queued (detection.Refreshed or Restated) sends no decision, and
// the digest quotes what holds now, not the words of then: a node stall
// that moved from memory to CPU is listed as a CPU stall. An entry whose
// incident is gone, resolved or holds no finding keeps its own.
func (c *Collector) current(ds []incident.Decision) []incident.Decision {
	out := slices.Clone(ds)
	for i, d := range out {
		p := c.env.Incidents.Incident(d.Incident.ID)
		if p == nil || p.State == incident.Resolved || len(p.Members) == 0 {
			continue
		}
		out[i].Incident.Members = p.Members
	}
	return out
}

// named gives copies of the decisions the API's spelling of their
// custom kinds (see Env.KindNames), so a digest line says
// "AutoscalingListener", as the incident's own message does.
func (c *Collector) named(ds []incident.Decision) []incident.Decision {
	out := slices.Clone(ds)
	for i := range out {
		names := c.kindNames(out[i].Incident)
		if len(names) == 0 {
			continue
		}
		merged := maps.Clone(out[i].Facts.KindNames)
		if merged == nil {
			merged = map[inventory.Kind]string{}
		}
		maps.Copy(merged, names)
		out[i].Facts.KindNames = merged
	}
	return out
}

// openListed are the incidents of the digest tier an earlier digest
// listed, or that fell to it from a thread, still failing, that people
// want to hear about.
func (c *Collector) openListed() []incident.Incident {
	var out []incident.Incident
	for _, p := range c.env.Incidents.Incidents() {
		if stillFailing(p) && p.Ack == nil && p.Tier == incident.Digest &&
			(!p.DigestedAt.IsZero() || p.Delivery.Demoted()) &&
			c.wanted(p) {
			out = append(out, p)
		}
	}
	return out
}

// wanted reports an incident people still want the daily lines of: one
// the scope let in (Scope) that nothing holds back now (Quiet). A silence
// or a maintenance window that began after people were told quiets the
// lines; the verdict on the announcement alone would keep them.
func (c *Collector) wanted(p incident.Incident) bool {
	return (c.env.Scope == nil || c.env.Scope(p)) &&
		(c.env.Quiet == nil || !c.env.Quiet(p))
}

// stillFailing reports an incident a digest may list as still failing.
// One that recovers (its hold can last half an hour, or hours for a
// root kwatch cannot verify) or that flaps and is healthy right now has
// no failure to list: "still failing" would be false. An open one
// counts without members too: after a restart they are on their way.
func stillFailing(p incident.Incident) bool {
	switch p.State {
	case incident.Open:
		return true
	case incident.Flapping, incident.Recovering:
		return len(p.Members) > 0
	}
	return false
}

// ongoingReason names what keeps failing, as Kubernetes does for an
// event: the reason of the root's own finding, else of the most serious
// one.
func ongoingReason(p incident.Incident) string {
	return strings.TrimPrefix(findingReason(p), reasons.UnusualEventPrefix)
}

func findingReason(p incident.Incident) string {
	var best detection.Finding
	for _, f := range p.Members {
		if f.Advisory {
			continue
		}
		own, bestOwn := f.Entity == p.Root, best.Entity == p.Root
		if best.Reason == "" || (own && !bestOwn) ||
			(own == bestOwn && (f.Severity > best.Severity ||
				(f.Severity == best.Severity && f.Reason < best.Reason))) {
			best = f
		}
	}
	return best.Reason
}

// timesSeen counts the events of the problem's reason about its root
// since it opened, as Kubernetes counted them; zero when unknown.
func (c *Collector) timesSeen(p incident.Incident, reason string) int {
	if c.env.History == nil || reason == "" {
		return 0
	}
	count := 0
	for _, note := range c.env.History.Notes(p.Root, p.Opened) {
		if note.Reason == reason && note.Warning {
			count += max(note.Count, 1)
		}
	}
	return count
}

// noteOngoing opens the digest window when a listed problem came back
// since its last digest and none has been said for OngoingEvery: a
// problem that never goes away must not stay unmentioned for good.
func (c *Collector) noteOngoing(now time.Time) {
	if c.env.History == nil || now.Sub(c.ongoingChecked) < ongoingCheckEvery {
		return
	}
	c.ongoingChecked = now
	listed := map[string]bool{}
	for _, p := range c.openListed() {
		listed[p.ID] = true
		count := c.timesSeen(p, ongoingReason(p))
		if c.cameBack(p.ID, count) && c.ongoingDue(p, now) &&
			c.Low.Since.IsZero() {
			c.Low.Since = now
		}
	}
	for id := range c.ongoingMarks {
		if !listed[id] {
			delete(c.ongoingMarks, id)
		}
	}
	c.forgetFolded()
}

// ongoingDue reports a listed problem that came back and may open a
// digest window of its own. One that is the same as a digest last
// listed it in full (ongoingSignature) waits a day since its last
// listing (incident.DigestReportEvery), as a return listed lately does
// (keepsComing): a failure that keeps coming back unchanged costs one
// digest of its own a day, not four, and that digest would only count
// it as "still failing, unchanged". One that changed (flaps now, fails
// for another reason, in more places, or with another cause) waits
// OngoingEvery. A worse stage or a page leaves the digest tier and is
// told at once, as before.
func (c *Collector) ongoingDue(p incident.Incident, now time.Time) bool {
	wait := OngoingEvery
	if c.sameAsShown(p) {
		wait = incident.DigestReportEvery
	}
	return now.Sub(p.DigestedAt) >= wait
}

// sameAsShown reports a problem a digest listed in full that did not
// change since (see splitOngoing). One with no such listing on record
// is not known to be the same.
func (c *Collector) sameAsShown(p incident.Incident) bool {
	last, ok := c.ongoingShown[p.ID]
	sig := ongoingSignature(p)
	return ok && (sig == "" || last.sig == sig)
}

// cameBack reports that a listed problem was seen more often than at
// the last check. The mark follows the count down too: notes age out
// of the model, and a count below a stale mark would hide a problem
// that really comes back.
func (c *Collector) cameBack(id string, count int) bool {
	mark, known := c.ongoingMarks[id]
	if !known {
		c.ongoingMarks[id] = count
		return false
	}
	mark = min(mark, count)
	c.ongoingMarks[id] = mark
	return count > mark
}

// forgetFolded drops the folded demotions of incidents that are gone.
func (c *Collector) forgetFolded() {
	if len(c.folded) == 0 {
		return
	}
	live := map[string]bool{}
	for _, p := range c.env.Incidents.Incidents() {
		live[p.ID] = true
	}
	for id := range c.folded {
		if !live[id] {
			delete(c.folded, id)
		}
	}
}

// markSeen remembers how often a problem a digest listed had been seen,
// so the next check can tell that it came back.
func (c *Collector) markSeen(p incident.Incident) {
	c.ongoingMarks[p.ID] = c.timesSeen(p, ongoingReason(p))
}
