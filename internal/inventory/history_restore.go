package inventory

import (
	"maps"
	"sort"
	"time"
)

// ChangeRetention is how long the model keeps changes and health marks
// in memory, and how far back a restart restores them from the state
// file. The rings are bounded by count, so a longer age costs nothing
// on a busy cluster.
const ChangeRetention = 24 * time.Hour

// RestoreChanges puts changes saved by an earlier run back into the
// change history, with their original times and actors. It is meant for
// startup, before the sources report: restored changes are history, not
// observations, so nothing marks the entities touched. It returns how
// many it kept. The rings keep their usual bounds.
func (m *Model) RestoreChanges(changes []Change) int {
	return m.RestoreHistory(changes, nil)
}

// RestoreHistory is RestoreChanges with pinned changes: older changes
// of the entities restored open incidents are about. They go to a ring
// of their own and outlive ChangeRetention (see PinnedRetention), so
// an incident that opened more than a day after its change still finds
// it, and its revert, after a restart. Both lists are put back in time
// order. It returns how many changes it kept.
func (m *Model) RestoreHistory(changes, pinned []Change) int {
	type restored struct {
		change Change
		pin    bool
	}
	sorted := make([]restored, 0, len(changes)+len(pinned))
	for _, change := range changes {
		sorted = append(sorted, restored{change: change})
	}
	for _, change := range pinned {
		sorted = append(sorted, restored{change: change, pin: true})
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].change.At.Before(sorted[j].change.At)
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := 0
	for _, r := range sorted {
		if r.change.Entity.IsZero() || r.change.At.IsZero() {
			continue
		}
		if r.pin {
			m.pinChange(r.change)
		} else {
			m.change(Observation{Entity: r.change.Entity,
				At: r.change.At, Change: r.change})
		}
		kept++
	}
	return kept
}

// RestoreHealth puts a health mark saved by an earlier run back, so the
// last healthy time of an entity survives a restart.
func (m *Model) RestoreHealth(id EntityID, mark HealthMark) {
	if id.IsZero() || mark.At.IsZero() {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.recordFor(id)
	rec.health = append(rec.health, mark)
	sort.SliceStable(rec.health, func(i, j int) bool {
		return rec.health[i].At.Before(rec.health[j].At)
	})
	if over := len(rec.health) - DefaultMaxHealthMarks; over > 0 {
		rec.health = append(rec.health[:0:0], rec.health[over:]...)
	}
}

// GoneAttributes returns a copy of the attributes a source handed over
// when it deleted the entity (see GoneAttribute), or nil.
func (m *Model) GoneAttributes(id EntityID) map[string]Value {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec := m.records[id]
	if rec == nil || rec.present {
		return nil
	}
	return maps.Clone(rec.goneAttrs)
}

// RestoreGone puts back the tombstone of an entity an earlier run saw
// deleted at at, with the attributes handed over with the deletion, so
// rules can still read who a deleted binding bound. It is meant for
// startup, with RestoreHistory, before the sources report: an entity
// they list again is present, and a present entity is left alone.
func (m *Model) RestoreGone(
	id EntityID, at time.Time, attrs map[string]Value,
) {
	if id.IsZero() || at.IsZero() {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.recordFor(id)
	if rec.present || rec.goneAt.After(at) {
		return
	}
	rec.goneAt, rec.goneAttrs = at, maps.Clone(attrs)
}
