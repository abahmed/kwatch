package incident

import "time"

// A restored incident whose findings came back inside the restore grace
// and then all left recovered while kwatch watched: the grace holds
// its state until the model is rebuilt, but the recovery is counted
// from when it was seen, as it is without a restart, not from the end
// of the grace.

// noteGraceLeft records now as when the last failing member left p,
// when that happens inside the restore grace and is no rewording of a
// failure that goes on; any other departure forgets an earlier one.
func (m *Manager) noteGraceLeft(
	p *Incident, now time.Time, stillFailing bool,
) {
	if hasFailingMember(p) {
		return
	}
	if !p.restored || stillFailing || !m.inGrace(p, now) {
		delete(m.graceLeft, p.ID)
		return
	}
	if m.graceLeft == nil {
		m.graceLeft = map[string]time.Time{}
	}
	m.graceLeft[p.ID] = now
}

// takeGraceLeft is when p's last member left inside the grace, once,
// or zero.
func (m *Manager) takeGraceLeft(p *Incident) time.Time {
	at := m.graceLeft[p.ID]
	delete(m.graceLeft, p.ID)
	return at
}
