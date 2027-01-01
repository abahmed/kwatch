package incident

import "time"

// The ratchet (keptTier) keeps the loudest tier an announced incident
// reached: de-escalation is told by the recovery. A page whose failures
// did not recover but moved to another incident with a revised cause is
// different: that incident speaks for them now, and its tier carries
// them. Kept, the leftover would page for an outage another incident
// tells, and say it is "kept at its highest level" for failures it no
// longer holds. So a page falls to what its members give it once every
// failure that left since the page was reached left by moving. A failure
// that recovered keeps the page, as before.

// tierLeft records how failures left an incident since its members last
// gave it the tier it holds. Not persisted: a restored incident keeps
// its tier until its members reach it again in this run.
type tierLeft struct {
	reached, moved, recovered bool
}

// reach compares computed, the tier the members give now, with held:
// at or above it, the members reached it again and nothing has left
// since. It reports whether they did.
func (l *tierLeft) reach(computed, held Tier) bool {
	if computed < held {
		return false
	}
	*l = tierLeft{reached: true}
	return true
}

// movedAway reports a tier reached in this run whose failures since
// then only moved to other incidents: none recovered.
func (l tierLeft) movedAway() bool {
	return l.reached && l.moved && !l.recovered
}

// easeMoved lowers an announced page to the tier its members give it
// when the failures that left since it was reached all moved to other
// incidents. The pagers opened a page: they are owed the lowering,
// once (loweredStep).
func (m *Manager) easeMoved(p *Incident, now time.Time) {
	if p.Tier != Page || !wasAnnounced(p) || len(p.Members) == 0 ||
		!p.left.movedAway() || m.inGrace(p, now) {
		return
	}
	base, why := tierWhy(p)
	computed := m.override.apply(p, base)
	if computed >= Page {
		return
	}
	m.setTier(p, computed, now, "its failures moved")
	p.left = tierLeft{reached: true}
	p.Pending.lowered = p.Delivery.SentTier() >= Page
	p.noteLevel(m.levelFor(p, base, why, computed))
	p.note(now, "tier lowered: the failures that paged moved to "+
		"another incident")
}
