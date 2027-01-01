package announce

import (
	"maps"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// CarrierDropped is the carrier the audit log names for a decision the
// digest took in and then left out: an update with nothing new to list,
// or the resolve of a blip nobody was told about. Nobody hears it.
const CarrierDropped = "dropped"

// maxListed bounds how many listed incidents are remembered.
const maxListed = 500

// DigestLine names one pending digest entry by its incident. The text of
// the line is written again from the incident when the digest is sent.
type DigestLine struct {
	ID     string
	Reason incident.Reason `json:",omitempty"`
	// Times and Window are the count of the daily line of returns
	// (incident.ReasonStillReturning): the incident starts a new count
	// with its next return, so after a restart only this keeps the one
	// the line told. Absent for other lines and in older files.
	Times  int           `json:",omitempty"`
	Window time.Duration `json:",omitempty"`
}

// DigestState is what the pending digest holds that no incident record
// keeps, persisted with the startup marker so a restart before the digest
// goes out loses nothing. The announcements waiting in the digest are not
// here: they are saved as held on their incidents and announced again.
type DigestState struct {
	// Since is when the first pending entry arrived.
	Since time.Time `json:",omitempty"`
	// Told are the pending lines of incidents people already heard of:
	// reminders, "failing again" and the daily count of returns (see
	// toldLine). They are not held on the incident.
	Told []DigestLine `json:",omitempty"`
	// Resolved are the pending resolves of incidents an earlier digest
	// listed.
	Resolved []DigestLine `json:",omitempty"`
	// Listed are the incidents a digest listed and that have not spoken
	// since: their first own message must introduce them in full.
	Listed []string `json:",omitempty"`
	// Shown are the ongoing problems a digest listed in full today, or
	// this week for one listed weekly, so a restart does not list them
	// in full again (see ongoing_compact.go).
	Shown []ShownLine `json:",omitempty"`
	// Risks are the risks a digest already named (riskKey), so a
	// restart does not name them again. Absent in older files.
	Risks []string `json:",omitempty"`
	// Planned are the mass scale-downs and scale-ups kwatch saw, so a
	// restart still knows which operations recur at the same time
	// every day (incident.PlannedOp). Absent in older files.
	Planned []incident.PlannedOp `json:",omitempty"`
	// Failing are when a digest last listed each notification as
	// still failing, in the last day, and FailingWoke when the digest
	// window last opened for such lines (ongoing_failing.go), so a
	// restart does not list them twice in a day. Absent in older files.
	Failing     []FailingLine `json:",omitempty"`
	FailingWoke time.Time     `json:",omitzero"`
}

// FailingLine is when a digest last listed a notification as still
// failing.
type FailingLine struct {
	ID string
	At time.Time
}

// ShownLine is how one ongoing problem was last listed in full. Day is
// the UTC date, or the ISO week ("2026-W48") of a weekly listing.
type ShownLine struct {
	ID, Day, Sig string
}

func (s DigestState) clone() DigestState {
	s.Told = slices.Clone(s.Told)
	s.Resolved = slices.Clone(s.Resolved)
	s.Listed = slices.Clone(s.Listed)
	s.Shown = slices.Clone(s.Shown)
	s.Risks = slices.Clone(s.Risks)
	s.Planned = incident.ClonePlanned(s.Planned)
	s.Failing = slices.Clone(s.Failing)
	return s
}

func (s DigestState) equal(o DigestState) bool {
	return s.Since.Equal(o.Since) && slices.Equal(s.Told, o.Told) &&
		slices.Equal(s.Resolved, o.Resolved) &&
		slices.Equal(s.Listed, o.Listed) && slices.Equal(s.Shown, o.Shown) &&
		slices.Equal(s.Risks, o.Risks) &&
		incident.EqualPlanned(s.Planned, o.Planned) &&
		slices.EqualFunc(s.Failing, o.Failing, func(a, b FailingLine) bool {
			return a.ID == b.ID && a.At.Equal(b.At)
		}) && s.FailingWoke.Equal(o.FailingWoke)
}

func linesOf(decisions []incident.Decision, told func(
	incident.Decision) bool) []DigestLine {
	var out []DigestLine
	for _, d := range decisions {
		if !told(d) {
			continue
		}
		line := DigestLine{ID: d.Incident.ID, Reason: d.Reason}
		if times, window := d.Incident.HeldReturns(); times > 0 &&
			d.Reason == incident.ReasonStillReturning {
			line.Times, line.Window = times, window
		}
		out = append(out, line)
	}
	return out
}

// toldLine reports a pending digest line of an incident people already
// heard of: a reminder, a "failing again", or the daily count of the
// returns of a louder incident. Its incident holds no announcement.
func toldLine(why incident.Reason) bool {
	return why == incident.ReasonReminder ||
		why == incident.ReasonFailingAgain ||
		why == incident.ReasonStillReturning
}

// pendingState is the digest state to persist now.
func (c *Collector) pendingState() DigestState {
	g := &c.Low
	state := DigestState{Since: g.Since, Listed: c.digested,
		Shown:   c.shownLines(),
		Risks:   slices.Sorted(maps.Keys(c.mentionedRisks)),
		Planned: c.plannedOps(), Failing: c.failingLines(),
		FailingWoke: c.failingWoke}
	state.Told = linesOf(g.Opened, func(d incident.Decision) bool {
		return toldLine(d.Reason)
	})
	state.Resolved = linesOf(g.Resolved, func(incident.Decision) bool {
		return true
	})
	return state
}

// saveDigest hands the writer the digest state when it changed.
func (c *Collector) saveDigest() {
	state := c.pendingState()
	if state.equal(c.Startup.Summary.Digest) {
		return
	}
	c.Startup.Summary.Digest = state.clone()
	c.env.SaveStartup(c.Startup.Summary)
}

// RestoreDigest rebuilds the pending digest of the previous run from the
// saved state and the restored incidents. A line whose incident is gone
// is left out.
func (c *Collector) RestoreDigest() {
	state := c.Startup.Summary.Digest
	c.digested = slices.Clone(state.Listed)
	if c.env.Incidents != nil {
		c.env.Incidents.RestorePlannedOps(state.Planned)
	}
	c.restoreShown(state.Shown)
	c.restoreFailing(state)
	for _, key := range state.Risks {
		c.mentionedRisks[key] = true
	}
	c.restoredSince = state.Since
	if len(state.Told)+len(state.Resolved) == 0 {
		return
	}
	known := map[string]incident.Incident{}
	for _, p := range c.env.Incidents.Incidents() {
		known[p.ID] = p
	}
	for _, line := range state.Told {
		if p, ok := known[line.ID]; ok {
			if line.Times > 0 {
				p = p.WithHeldReturns(line.Times, line.Window)
			}
			c.Low.Opened = append(c.Low.Opened, incident.Decision{
				Action: incident.Update, Incident: p, Reason: line.Reason})
		}
	}
	// A resolve keeps its saved reason: one that stopped tracking a
	// failure must not read as "healthy again" after a restart.
	for _, line := range state.Resolved {
		if p, ok := known[line.ID]; ok {
			c.Low.Resolved = append(c.Low.Resolved, incident.Decision{
				Action: incident.Resolve, Incident: p,
				Reason: line.Reason})
		}
	}
	if len(c.Low.Opened)+len(c.Low.Resolved) > 0 {
		c.Low.Since = state.Since
		c.restoredSince = time.Time{}
	}
}

// windowStart is when a digest window opened by d at now began. The
// announcements held in the previous run's digest are saved on their
// incidents, not with the digest, and come back as new entries: one of
// a restored incident that opens the window inside the restore grace
// keeps the saved start, so the digest goes out when it was due, not a
// window later. The saved start is used once at most.
func (c *Collector) windowStart(
	now time.Time, d incident.Decision,
) time.Time {
	since := c.restoredSince
	c.restoredSince = time.Time{}
	m := c.env.Incidents
	if since.IsZero() || since.After(now) || m == nil ||
		!m.InRestoreWindow(now) || !m.Restored(d.Incident.ID) {
		return now
	}
	return since
}

// markListed remembers that a digest listed incident id.
func (c *Collector) markListed(id string) {
	if slices.Contains(c.digested, id) {
		return
	}
	c.digested = append(c.digested, id)
	if over := len(c.digested) - maxListed; over > 0 {
		c.digested = slices.Clone(c.digested[over:])
	}
}

// takeListed reports whether a digest listed incident id and it has not
// spoken since, and forgets it: from now on it has spoken.
func (c *Collector) takeListed(id string) bool {
	i := slices.Index(c.digested, id)
	if i < 0 {
		return false
	}
	c.digested = slices.Delete(slices.Clone(c.digested), i, i+1)
	return true
}
