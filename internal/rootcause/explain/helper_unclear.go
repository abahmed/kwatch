package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A failing helper container (an init container, a sidecar) explains
// the pod it blocks as a fault of the workload itself (Row.Inside).
// One that calls a Service with no ready endpoint may fail because of
// that Service. When nothing explains its own failure (its log is not
// readable, say), blaming it would blame its workload for what the
// Service's pods may cause. So it is held: it states nothing and keeps
// the failures it covers together, as a stated cause would.

// unclearHelperReason is why a held helper is not stated.
const unclearHelperReason = "nothing says why it fails, and a Service " +
	"it calls has no ready endpoint"

// unclearHelper reports a container chosen for the pod it blocks whose
// own failure no other viable candidate explains, while a Service it
// calls has no ready endpoint.
func (v *view) unclearHelper(c *candidate, viable []scored) bool {
	if c.id.Kind != kube.KindContainer ||
		c.bestMatch().match.row.Link != LinkBlocks {
		return false
	}
	for _, s := range viable {
		if _, ok := s.c.covers[c.id]; ok && s.c != c {
			return false
		}
	}
	e, ok := v.s.Model.Entity(c.id)
	return ok && v.callsEmptyService(e)
}

// holdUnclear makes a held cause of each unclear helper, covering the
// failures of the area that no stated cause or earlier helper covers,
// and records why it was not stated.
func (v *view) holdUnclear(
	unclear []scored, stated []Cause, inArea map[inventory.EntityID]bool,
	rejected map[inventory.EntityID]rejectNote,
) []Cause {
	taken := map[inventory.EntityID]bool{}
	for _, cause := range stated {
		for _, id := range cause.Covers {
			taken[id] = true
		}
	}
	var out []Cause
	for _, s := range unclear {
		if _, ok := rejected[s.c.id]; !ok {
			rejected[s.c.id] = rejectNote{reason: unclearHelperReason}
		}
		cause := v.causeOf(s)
		cause.Covers = nil
		for _, id := range sortedKeys(s.c.covers) {
			if inArea[id] && !taken[id] {
				cause.Covers = append(cause.Covers, id)
				taken[id] = true
			}
		}
		if len(cause.Covers) > 0 {
			out = append(out, cause)
		}
	}
	return out
}

// withHeld adds to the failures no stated cause covers those the held
// helpers cover.
func withHeld(
	uncovered []inventory.EntityID, held []Cause,
) []inventory.EntityID {
	if len(held) == 0 {
		return uncovered
	}
	ids := idSet(uncovered)
	for _, cause := range held {
		for _, id := range cause.Covers {
			ids[id] = true
		}
	}
	return sortedKeys(ids)
}
