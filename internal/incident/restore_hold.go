package incident

import "time"

// Right after a restart the model is still being rebuilt, and a failure
// of an object a restored incident was saved with may be placed for a
// while at a root that only the partial model points to: a leftover
// webhook at the gone Service it calls, before the release it was left
// by is read again. Announced, that placement would open a new thread
// and take the restored incident over, and a few minutes later both
// would be undone, each step told.
//
// So a new incident whose failure was saved with a restored live
// incident still in the restore grace waits for that grace to end
// before its first message (savedHold), and the restored incident stays
// in the grace while its saved failure sits in such a new incident
// (savedAway). If the failure is still placed elsewhere when the grace
// ends, the new incident goes on as usual: it is announced, and the
// restored one is handed over to it.

// savedHold is the restored live incident still in the restore grace
// that a failure of p, a new incident of this run, was saved with; nil
// when there is none.
func (m *Manager) savedHold(p *Incident, now time.Time) *Incident {
	if p.restored {
		return nil
	}
	for key := range p.Members {
		q := m.savedHolder(key.Entity)
		if q != nil && q != p && m.inGrace(q, now) {
			return q
		}
	}
	return nil
}

// savedAway reports a restored incident p whose saved failure is now a
// member of an incident opened in this run: where it belongs is not
// settled yet, so the model p is judged from is not rebuilt.
func (m *Manager) savedAway(p *Incident) bool {
	for key, id := range m.byMember {
		q := m.incidents[id]
		if q != nil && q != p && !q.restored &&
			m.rejoin.of[key.Entity] == p.ID {
			return true
		}
	}
	return false
}

// settleHeld moves the settle deadline at of a new incident whose
// failure a restored incident in the grace was saved with to the end
// of that grace.
func (m *Manager) settleHeld(
	p *Incident, at, now time.Time,
) time.Time {
	q := m.savedHold(p, now)
	if q == nil {
		return at
	}
	if end := m.graceEnd(q, now); at.Before(end) {
		return end
	}
	return at
}
