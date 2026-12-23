package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// withoutAskers takes out the workloads that fail only for want of an
// object that does not exist, such as the StorageClass of their claim:
// the release asked for it, and their callers wait for them. What the
// callers show is handed to the object. Told as two causes, one failure
// would be told twice.
func (v *view) withoutAskers(
	viable []scored,
) ([]scored, map[inventory.EntityID]bool) {
	askers := map[inventory.EntityID]bool{}
	var kept []scored
	for _, s := range viable {
		if slices.Contains(kube.WorkloadKinds, s.c.id.Kind) &&
			!s.c.isSelf() {
			if object := v.askedFor(s.c, viable); object != nil {
				handOver(s.c, object)
				askers[s.c.id] = true
				continue
			}
		}
		kept = append(kept, s)
	}
	return kept, askers
}

// askedFor is the missing object that explains why a workload fails: all
// it is blamed for but the failures of its callers, and at least one
// through the workload itself. Nil when there is none.
func (v *view) askedFor(c *candidate, viable []scored) *candidate {
	for _, s := range viable {
		if s.c.id != c.id &&
			s.c.bestMatch().match.causeMode == ModeMissing &&
			v.explainsAsker(s.c, c) {
			return s.c
		}
	}
	return nil
}

func (v *view) explainsAsker(object, asker *candidate) bool {
	own := false
	for effect, blamed := range asker.covers {
		how, ok := object.covers[effect]
		if !ok {
			if blamed.link != LinkBacks && !blamed.derived {
				return false
			}
			continue
		}
		// The object reaches a caller through the workload's pods, which
		// may not count as failing yet.
		own = own || v.anchorOf(effect) == asker.id ||
			slices.ContainsFunc(how.chain, func(id inventory.EntityID) bool {
				return v.anchorOf(id) == asker.id
			})
	}
	return own
}

// handOver gives the object what the asker's callers show.
func handOver(asker, object *candidate) {
	for effect := range asker.covers {
		if _, ok := object.covers[effect]; !ok {
			object.setCover(effect, coverage{derived: true,
				match: rowMatch{row: chainRow},
				chain: []inventory.EntityID{object.id, asker.id, effect}})
		}
	}
}
