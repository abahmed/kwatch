package incident

import "time"

// A restored incident that was recovering when kwatch stopped may see
// its findings again inside the restore grace. Most are read again by
// the restart: the failure that left is listed once more, and a finding
// read again keeps the start it had, from before the recovery. That is
// no flap. A finding whose start is after the incident began recovering
// is a failure that came back while it recovered, a flap cycle as it is
// without the restart, but only when that start is known to be older
// than the restart: a start read from the detection clocks, the model's
// restored clocks or Kubernetes, all of it before the clocks were saved.
// A later start can be only when this run first saw an older failure
// again, which is indistinguishable from a new one; it adds no cycle,
// so at most one cycle is lost per restart and none is made up.

// RestoredStarts records when the detection clocks this run restored
// were saved: a finding start before it was read before the restart.
func (m *Manager) RestoredStarts(savedAt time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.startsSaved = savedAt
}

// returnHidden reports a recovering incident whose findings are back
// but proved no recovery: a root kind kwatch cannot observe, or a
// restored incident whose findings the restart reads again (readAgain).
func (m *Manager) returnHidden(p *Incident, now time.Time) bool {
	return m.readAgain(p, now) || !m.verifiable(p)
}

// readAgain reports a restored incident inside the restore grace whose
// findings are read again by the restart rather than back
// (backAfterRecovery): their return is no flap cycle.
func (m *Manager) readAgain(p *Incident, now time.Time) bool {
	return m.inGrace(p, now) && !m.backAfterRecovery(p)
}

// backAfterRecovery reports a failing member of p whose failure began
// after p began recovering and before the restored clocks were saved.
func (m *Manager) backAfterRecovery(p *Incident) bool {
	if p.RecoveringSince.IsZero() || m.startsSaved.IsZero() {
		return false
	}
	for _, f := range p.Members {
		if !f.Advisory && f.Since.After(p.RecoveringSince) &&
			f.Since.Before(m.startsSaved) {
			return true
		}
	}
	return false
}
