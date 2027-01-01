package pipeline

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A recheck is when an entity is due to be judged again, because a
// detector asked for a later look. The pending rechecks are saved with
// the clocks and scheduled again at start. Without them the restart's
// list asks for fresh ones from its own evaluation, so an entity is
// judged again at a time the run would not have judged it: a finding
// whose truth changes with time alone (an event grown older than a
// window, say) then flips there, in the restored run only.

// recheckClock is one pending recheck: the entity and when it is due.
type recheckClock struct {
	Entity inventory.EntityID
	At     time.Time
}

// maxRecheckClocks bounds the rechecks one export holds, the soonest
// due first. One left out is asked again by the restart's evaluation
// of its entity, as before rechecks were saved.
const maxRecheckClocks = 4096

// export lists the pending rechecks, soonest due first, in a stable
// order, at most maxRecheckClocks. A nil set has none.
func (r *rechecks) export() []recheckClock {
	if r == nil || len(r.items) == 0 {
		return nil
	}
	out := make([]recheckClock, 0, len(r.items))
	for _, item := range r.items {
		out = append(out, recheckClock{Entity: item.id, At: item.at})
	}
	slices.SortFunc(out, func(a, b recheckClock) int {
		if c := a.At.Compare(b.At); c != 0 {
			return c
		}
		return strings.Compare(a.Entity.String(), b.Entity.String())
	})
	return out[:min(len(out), maxRecheckClocks)]
}

// seed schedules restored rechecks. One already pending keeps the
// earlier time, as schedule does.
func (r *rechecks) seed(list []recheckClock) {
	for _, c := range list {
		r.schedule(c.Entity, c.At)
	}
}
