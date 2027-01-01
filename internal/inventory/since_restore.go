package inventory

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"sort"
	"time"
)

// After a restart every attribute is first seen again by the relist, so
// its Since, and the entity's FirstSeen, become the restart time and
// every wait a detector counts from them starts over. The clocks of the
// entities that matter are saved with the state (ExportClocks) and put
// back as the relist delivers them (RestoreClocks): an attribute whose
// first value after the restart is the value saved keeps its saved
// Since and Flips. One whose value changed while kwatch was down, or
// that comes after the restore window, starts at its observation as
// before. Nothing is extrapolated: a restored time is one kwatch saw.

// EntityClock is the saved clock of one entity: its first sighting and
// the clocks of its attributes. Parent and ParentUID name the object an
// entity without a UID of its own is part of, such as a container's
// pod, and that object's UID: the clock belongs to that object only.
// Clocks saved before they existed leave them empty.
type EntityClock struct {
	Entity    EntityID
	UID       string    `json:",omitempty"`
	Parent    EntityID  `json:",omitzero"`
	ParentUID string    `json:",omitempty"`
	FirstSeen time.Time `json:",omitzero"`
	Attrs     []AttrClock
}

// AttrClock is the saved clock of one attribute: a hash of its value,
// since when it held it (zero when since FirstSeen) and its flips.
type AttrClock struct {
	Name  string
	Hash  uint64
	Since time.Time   `json:",omitzero"`
	Flips []time.Time `json:",omitempty"`
}

// MaxClockAttrs bounds the attribute clocks one export holds.
const MaxClockAttrs = 32768

// valueHash is a stable hash of a value: its kind, text and number.
func valueHash(v Value) uint64 {
	h := fnv.New64a()
	var buf [9]byte
	buf[0] = byte(v.kind)
	binary.LittleEndian.PutUint64(buf[1:], math.Float64bits(v.num))
	_, _ = h.Write(buf[:])
	_, _ = h.Write([]byte(v.text))
	return h.Sum64()
}

// ExportClocks returns the clocks of the present entities in ids and of
// those with an attribute that changed after their first sighting at or
// after recent, at most MaxClockAttrs attributes in all, the entities
// with the newest change first.
func (m *Model) ExportClocks(
	ids []EntityID, recent time.Time,
) []EntityClock {
	m.mu.RLock()
	defer m.mu.RUnlock()
	asked := make(map[EntityID]bool, len(ids))
	for _, id := range ids {
		asked[id] = true
	}
	type picked struct {
		clock  EntityClock
		latest time.Time
	}
	var all []picked
	for id, rec := range m.records {
		if !rec.present {
			continue
		}
		latest := rec.latestChange()
		if asked[id] || (!latest.IsZero() && !latest.Before(recent)) {
			c := rec.clock(id)
			c.Parent, c.ParentUID = m.parentOf(id, rec)
			all = append(all, picked{c, latest})
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if !all[i].latest.Equal(all[j].latest) {
			return all[i].latest.After(all[j].latest)
		}
		return all[i].clock.Entity.String() < all[j].clock.Entity.String()
	})
	out := make([]EntityClock, 0, len(all))
	room := MaxClockAttrs
	for _, p := range all {
		if room -= len(p.clock.Attrs); room < 0 {
			break
		}
		out = append(out, p.clock)
	}
	return out
}

// latestChange is the newest Since of an attribute that changed after
// the entity was first seen; zero when none did.
func (r *record) latestChange() time.Time {
	var latest time.Time
	for i := range r.attrs {
		since := r.attrs[i].since
		if since.After(r.entity.FirstSeen) && since.After(latest) {
			latest = since
		}
	}
	return latest
}

// parentOf is the object an entity without a UID of its own is part
// of, and that object's UID: its one PartOf target with a UID. Both are
// zero for an entity with a UID or without such a target.
func (m *Model) parentOf(id EntityID, rec *record) (EntityID, string) {
	if rec.entity.UID != "" {
		return EntityID{}, ""
	}
	targets := m.edges.neighbors(id, PartOf, Outgoing)
	if len(targets) != 1 {
		return EntityID{}, ""
	}
	parent := m.records[targets[0]]
	if parent == nil || !parent.present || parent.entity.UID == "" {
		return EntityID{}, ""
	}
	return targets[0], parent.entity.UID
}

// clock is the saved clock of the record.
func (r *record) clock(id EntityID) EntityClock {
	out := EntityClock{Entity: id, UID: r.entity.UID,
		FirstSeen: r.entity.FirstSeen,
		Attrs:     make([]AttrClock, 0, len(r.attrs))}
	for i := range r.attrs {
		e := &r.attrs[i]
		a := AttrClock{Name: e.name.Value(), Hash: valueHash(e.value())}
		if !e.since.Equal(r.entity.FirstSeen) {
			a.Since = e.since
		}
		if e.flips != nil {
			a.Flips = append([]time.Time(nil), *e.flips...)
		}
		out.Attrs = append(out.Attrs, a)
	}
	return out
}
