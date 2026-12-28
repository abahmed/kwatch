package incident

import (
	"maps"
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
)

// maxReached bounds the workloads an incident remembers as having failed.
const maxReached = 24

// Parts are the workloads of an incident that lasts: those that failed
// during it and are fully ready again, and those that still fail.
type Parts struct {
	Recovered, Failing []inventory.EntityID
}

// failingWorkloads are the workloads p's members fail in, sorted.
func (p *Incident) failingWorkloads() []inventory.EntityID {
	found := map[inventory.EntityID]struct{}{}
	for key, f := range p.Members {
		id := key.Entity
		if w, ok := p.Belongs[id]; ok {
			id = w
		}
		if !f.Advisory && IsWorkload(id.Kind) {
			found[id] = struct{}{}
		}
	}
	return slices.SortedFunc(maps.Keys(found), compareIDs)
}

// noteReached remembers the workloads that fail in p, up to maxReached.
func (p *Incident) noteReached() {
	if len(p.marks.Reached) >= maxReached {
		return
	}
	reached := slices.Clone(p.marks.Reached)
	for _, id := range p.failingWorkloads() {
		if len(reached) == maxReached {
			break
		}
		if !slices.Contains(reached, id) {
			reached = append(reached, id)
		}
	}
	p.marks.Reached = reached
}

// partsOf splits the workloads that failed in p, or is nil unless some
// recovered while others still fail. Recovered is read, not concluded
// from silence: every replica the workload asks for is ready, and no
// other incident is about it.
func (m *Manager) partsOf(p *Incident) *Parts {
	if m.model == nil {
		return nil
	}
	parts := Parts{Failing: p.failingWorkloads()}
	for _, id := range p.marks.Reached {
		if slices.Contains(parts.Failing, id) || m.hasFailure(id) {
			continue
		}
		desired, ready, ok := ReplicasOf(m.model, id)
		if ok && desired > 0 && ready >= desired {
			parts.Recovered = append(parts.Recovered, id)
		}
	}
	if len(parts.Recovered) == 0 || len(parts.Failing) == 0 {
		return nil
	}
	slices.SortFunc(parts.Recovered, compareIDs)
	return &parts
}
