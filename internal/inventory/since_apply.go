package inventory

import (
	"maps"
	"slices"
	"time"
)

// clockRestore holds saved clocks until the relist delivers their
// entities, and no longer than until.
type clockRestore struct {
	until    time.Time
	byEntity map[EntityID]*pendingClock
}

// pendingClock is the saved clock of one entity not delivered yet, its
// attributes by name.
type pendingClock struct {
	uid       string
	parent    EntityID
	parentUID string
	firstSeen time.Time
	attrs     map[string]AttrClock
}

// RestoreClocks keeps saved clocks (ExportClocks) for the observations
// before until: the first observation of an entity with the UID saved
// gets back its FirstSeen, and the first value of each attribute that
// hashes as the one saved gets back its Since and Flips. It returns how
// many entities it keeps. Call it before the sources report.
func (m *Model) RestoreClocks(list []EntityClock, until time.Time) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := &clockRestore{until: until,
		byEntity: make(map[EntityID]*pendingClock, len(list))}
	for _, c := range list {
		if c.Entity.IsZero() {
			continue
		}
		p := &pendingClock{uid: c.UID, parent: c.Parent,
			parentUID: c.ParentUID, firstSeen: c.FirstSeen,
			attrs: make(map[string]AttrClock, len(c.Attrs))}
		for _, a := range c.Attrs {
			if len(a.Flips) > MaxAttributeFlips {
				a.Flips = a.Flips[len(a.Flips)-MaxAttributeFlips:]
			}
			p.attrs[a.Name] = a
		}
		r.byEntity[c.Entity] = p
	}
	m.clocks = nil
	if len(r.byEntity) > 0 {
		m.clocks = r
	}
	return len(r.byEntity)
}

// pendingClock is the saved clock observation brings back, or nil. The
// restore ends at its bound; a different object under the same name, or
// a part of one (the container of a pod created again), drops its clock.
func (m *Model) pendingClock(observation Observation) *pendingClock {
	if m.clocks == nil {
		return nil
	}
	if !observation.At.Before(m.clocks.until) {
		m.clocks = nil
		return nil
	}
	p := m.clocks.byEntity[observation.Entity]
	if p == nil {
		return nil
	}
	if (p.uid != "" && observation.UID != "" && p.uid != observation.UID) ||
		!m.sameParent(p) {
		delete(m.clocks.byEntity, observation.Entity)
		return nil
	}
	return p
}

// sameParent reports whether the object the saved clock's entity is part
// of is present with the UID saved. A clock saved without one passes.
func (m *Model) sameParent(p *pendingClock) bool {
	if p.parentUID == "" {
		return true
	}
	parent := m.records[p.parent]
	return parent != nil && parent.present &&
		parent.entity.UID == p.parentUID
}

// missingAttrs lists the names of attrs the record does not hold yet.
func (r *record) missingAttrs(attrs map[string]Value) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(attrs)) {
		if _, found := r.findAttr(name); !found {
			out = append(out, name)
		}
	}
	return out
}

// applyClock puts the saved clocks back on the attributes named fresh,
// just set for the first time, whose value is the one saved, and the
// first sighting on an entity that just appeared. Each saved clock is
// used once.
func (m *Model) applyClock(
	id EntityID, rec *record, p *pendingClock, appeared bool,
	fresh []string,
) {
	if appeared && !p.firstSeen.IsZero() {
		rec.entity.FirstSeen = p.firstSeen
	}
	for _, name := range fresh {
		saved, ok := p.attrs[name]
		if !ok {
			continue
		}
		delete(p.attrs, name)
		i, found := rec.findAttr(name)
		if !found || valueHash(rec.attrs[i].value()) != saved.Hash {
			continue
		}
		e := &rec.attrs[i]
		e.since = saved.Since
		if e.since.IsZero() {
			e.since = p.firstSeen
		}
		e.flips = nil
		if len(saved.Flips) > 0 {
			flips := slices.Clone(saved.Flips)
			e.flips = &flips
		}
	}
	if len(p.attrs) == 0 {
		delete(m.clocks.byEntity, id)
	}
}
