package detection

import (
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// OnsetClock is one remembered state, saved so a restart keeps the
// waiting periods and tracked values detectors counted (see onsets).
// FirstSeen is the entity's first sighting when the state was counted,
// which tells the object apart from one created again under its name;
// states saved before it existed leave it zero.
type OnsetClock struct {
	Entity    inventory.EntityID
	Key       string
	At        time.Time
	Owner     string    `json:",omitempty"`
	Tracked   bool      `json:",omitempty"`
	Kept      bool      `json:",omitempty"`
	FirstSeen time.Time `json:",omitzero"`
}

// MaxOnsetClocks bounds the states one export holds, the starts of
// raised findings (KeptSince) aside.
const MaxOnsetClocks = 4096

// MaxKeptStarts bounds the starts of raised findings one export holds.
// They have a budget of their own, so they never take a wait's place.
const MaxKeptStarts = 4096

// ExportOnsets returns the remembered states, at most MaxOnsetClocks,
// and the kept starts, at most MaxKeptStarts, each in a stable order:
// the oldest kept. An old state is a wait that took long to count and
// may be about to end; a new one loses little when a restart counts it
// again. An old start is a failure that began long ago; a new one is
// read again near where it was.
func (r *Registry) ExportOnsets() []OnsetClock {
	o := r.onsets
	o.mu.Lock()
	var states, kept []OnsetClock
	for id, byKey := range o.byEntity {
		for key, entry := range byKey {
			c := OnsetClock{Entity: id, Key: key, At: entry.at,
				Owner: entry.owner, Tracked: entry.tracked,
				Kept: entry.kept, FirstSeen: entry.seen}
			if entry.kept {
				kept = append(kept, c)
			} else {
				states = append(states, c)
			}
		}
	}
	o.mu.Unlock()
	return append(oldestClocks(states, MaxOnsetClocks),
		oldestClocks(kept, MaxKeptStarts)...)
}

// oldestClocks sorts list oldest first, in a stable order, and keeps
// the first limit.
func oldestClocks(list []OnsetClock, limit int) []OnsetClock {
	sort.Slice(list, func(i, j int) bool {
		if !list[i].At.Equal(list[j].At) {
			return list[i].At.Before(list[j].At)
		}
		if a, b := list[i].Entity.String(), list[j].Entity.String(); a != b {
			return a < b
		}
		return list[i].Key < list[j].Key
	})
	return list[:min(len(list), limit)]
}

// RestoreOnsets puts saved states back before the first evaluation. An
// entity already evaluated keeps what it has. Like any state, a restored
// one is forgotten by the first evaluation that does not ask for it, and
// by the first of another object under the same name (sameObject).
// It returns how many it restored.
func (r *Registry) RestoreOnsets(list []OnsetClock) int {
	o := r.onsets
	o.mu.Lock()
	defer o.mu.Unlock()
	fresh := map[inventory.EntityID]bool{}
	restored := 0
	for _, c := range list {
		if c.Entity.IsZero() || c.Key == "" || c.At.IsZero() {
			continue
		}
		states, known := o.byEntity[c.Entity]
		if known && !fresh[c.Entity] {
			continue
		}
		if !known {
			states = map[string]onsetEntry{}
			o.byEntity[c.Entity] = states
			fresh[c.Entity] = true
		}
		states[c.Key] = onsetEntry{at: c.At, owner: c.Owner,
			tracked: c.Tracked, kept: c.Kept, seen: c.FirstSeen,
			restored: true}
		restored++
	}
	return restored
}
