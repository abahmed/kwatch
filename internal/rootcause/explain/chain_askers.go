package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// withoutAskers takes out the workloads that fail only for want of an
// object that does not exist, such as the StorageClass of their claim,
// when that object explains everything they are blamed for: the release
// asked for it, and their callers wait for them. Told as two causes,
// one failure would be told twice.
func (v *view) withoutAskers(
	viable []scored,
) ([]scored, map[inventory.EntityID]bool) {
	askers := map[inventory.EntityID]bool{}
	var kept []scored
	for _, s := range viable {
		if slices.Contains(kube.WorkloadKinds, s.c.id.Kind) &&
			!s.c.isSelf() && v.asksForMissing(s.c, viable) {
			askers[s.c.id] = true
			continue
		}
		kept = append(kept, s)
	}
	return kept, askers
}

// asksForMissing reports a workload all of whose blame a missing object
// explains, and through the workload itself.
func (v *view) asksForMissing(c *candidate, viable []scored) bool {
	return slices.ContainsFunc(viable, func(s scored) bool {
		if s.c.id == c.id || s.c.bestMatch().match.causeMode != ModeMissing {
			return false
		}
		own := false
		for effect := range c.covers {
			how, ok := s.c.covers[effect]
			if !ok {
				return false
			}
			// The object reaches a caller through the workload's pods,
			// which may not count as failing yet.
			own = own || v.anchorOf(effect) == c.id ||
				slices.ContainsFunc(how.chain, func(id inventory.EntityID) bool {
					return v.anchorOf(id) == c.id
				})
		}
		return own
	})
}
