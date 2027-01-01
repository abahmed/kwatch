package pipeline

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// staleHolds remembers the entities whose findings were held because
// their kind's watch was stale (detection.Evaluation.Stale). The list
// that ends the gap brings only the objects that changed in it: an
// unchanged node raises no event, and without this list it would be
// judged again only at its next recheck, a minute on. The pods listed
// with it would then be explained without it, by a cause that fits less.
// So once a watch gets through again (Dependencies.Resynced), every held
// entity is judged at once.
type staleHolds struct {
	held map[inventory.EntityID]struct{}
	// seen is the latest resync already released.
	seen time.Time
}

// record notes whether id's last evaluation was held over a stale
// watch.
func (h *staleHolds) record(id inventory.EntityID, stale bool) {
	if !stale {
		delete(h.held, id)
		return
	}
	if h.held == nil {
		h.held = map[inventory.EntityID]struct{}{}
	}
	h.held[id] = struct{}{}
}

// ready removes and returns the held entities once a resync newer than
// the last one released is listed, in a stable order.
func (h *staleHolds) ready(
	resynced func() []time.Time,
) []inventory.EntityID {
	if resynced == nil || len(h.held) == 0 {
		return nil
	}
	latest := h.seen
	for _, at := range resynced() {
		latest = laterTime(latest, at)
	}
	if !latest.After(h.seen) {
		return nil
	}
	h.seen = latest
	out := make([]inventory.EntityID, 0, len(h.held))
	for id := range h.held {
		out = append(out, id)
	}
	h.held = nil
	slices.SortFunc(out, func(a, b inventory.EntityID) int {
		return strings.Compare(a.String(), b.String())
	})
	return out
}

func laterTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
