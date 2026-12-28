package incident

import "time"

// An incident whose last failure left while its recovery could not be
// decided yet, inside the restore grace or while kwatch cannot observe
// the object, recovered while kwatch watched: the wait holds its state,
// but the failure is counted to when it was last seen, as it is without
// a wait, not to the end of the wait.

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

// keepCleared remembers when the failure of p, now held for missing
// data, was last seen: when it began recovering, else now, the first
// tick after its last failure left.
func (m *Manager) keepCleared(p *Incident, now time.Time) {
	if _, kept := m.graceLeft[p.ID]; kept {
		return
	}
	if p.State == Recovering && !p.RecoveringSince.IsZero() {
		now = p.RecoveringSince
	}
	if m.graceLeft == nil {
		m.graceLeft = map[string]time.Time{}
	}
	m.graceLeft[p.ID] = now
}

// endAtCleared ends the failure of p, which is resolving, when it was
// last seen: the hold is over, so its start may say so.
func (m *Manager) endAtCleared(p *Incident) {
	at := m.takeGraceLeft(p)
	if at.After(p.Opened) && at.Before(p.RecoveringSince) {
		p.RecoveringSince = at
	}
}
