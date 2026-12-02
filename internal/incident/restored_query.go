package incident

import "time"

// Restored reports whether incident id was loaded from the state file of
// an earlier run. The announce layer reads it: what such an incident does
// right after a restart is folded into the restored-incidents summary,
// not posted one by one.
func (m *Manager) Restored(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.incidents[id]
	return p != nil && p.restored
}

// InRestoreWindow reports whether now is inside the restore grace of a
// start that restored live incidents: the upper bound, however soon the
// model counts as rebuilt.
func (m *Manager) InRestoreWindow(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bootQuiet(now)
}

// InRestoreFall reports whether now is close enough to the end of the
// restore grace for a restored incident's fall to the digest tier to
// be the restart's. Those fall once the grace is over (reassess waits
// for it, and for MaterialGap since the last update, which the grace
// outlasts), and their update follows ReviseSettle later. A later fall
// is the incident's own news, as without the restart.
func (m *Manager) InRestoreFall(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.restoreGrace.IsZero() && now.Before(
		m.restoreGrace.Add(m.cfg.ReviseSettle+restoreFallMargin))
}

// restoreFallMargin is the ticks a fall at the grace end may take.
const restoreFallMargin = time.Minute
