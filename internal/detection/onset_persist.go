package detection

import (
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// OnsetClock is one remembered state, saved so a restart keeps the
// waiting periods and tracked values detectors counted (see onsets).
type OnsetClock struct {
	Entity  inventory.EntityID
	Key     string
	At      time.Time
	Owner   string `json:",omitempty"`
	Tracked bool   `json:",omitempty"`
}

// MaxOnsetClocks bounds the states one export holds.
const MaxOnsetClocks = 4096

// ExportOnsets returns the remembered states, at most MaxOnsetClocks,
// the newest kept, in a stable order.
func (r *Registry) ExportOnsets() []OnsetClock {
	o := r.onsets
	o.mu.Lock()
	var out []OnsetClock
	for id, states := range o.byEntity {
		for key, entry := range states {
			out = append(out, OnsetClock{Entity: id, Key: key,
				At: entry.at, Owner: entry.owner, Tracked: entry.tracked})
		}
	}
	o.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		if a, b := out[i].Entity.String(), out[j].Entity.String(); a != b {
			return a < b
		}
		return out[i].Key < out[j].Key
	})
	return out[:min(len(out), MaxOnsetClocks)]
}

// RestoreOnsets puts saved states back before the first evaluation. An
// entity already evaluated keeps what it has. Like any state, a restored
// one is forgotten by the first evaluation that does not ask for it.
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
			tracked: c.Tracked}
		restored++
	}
	return restored
}
