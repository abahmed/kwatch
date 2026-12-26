package inventory

import "time"

// MarkWorked records that a run of workload lasted long enough to count
// as working, at at. The memory is not saved: after a restart of kwatch
// it is empty until the next such run.
func (m *Model) MarkWorked(workload EntityID, at time.Time) {
	if workload.IsZero() || at.IsZero() {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.recordFor(workload)
	if at.After(rec.worked) {
		rec.worked = at
	}
}

// LastWorked is when a run of workload last counted as working, or zero.
func (m *Model) LastWorked(workload EntityID) time.Time {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if rec := m.records[workload]; rec != nil {
		return rec.worked
	}
	return time.Time{}
}
