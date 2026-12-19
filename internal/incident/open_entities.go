package incident

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// OpenEntities lists the objects the open incidents are about: the
// root, the subject, the members, the impact, the merged roots and the
// objects the incident knows a workload for, and the root and the
// object of the change its cause blames. The model keeps the tombstones
// of short-lived objects (pods, containers, the custom resources of a
// churning kind) beyond their usual age while an open incident names
// them (inventory.Model.HoldTombstones). Each
// object is listed once, in no set order.
func (m *Manager) OpenEntities() []inventory.EntityID {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[inventory.EntityID]bool{}
	for _, p := range m.incidents {
		if p.State == Resolved {
			continue
		}
		seen[p.Root], seen[p.Subject] = true, true
		for _, member := range p.Members {
			seen[member.Entity] = true
		}
		for _, id := range p.Impact {
			seen[id] = true
		}
		for _, id := range p.Merged {
			seen[id] = true
		}
		for id := range p.Belongs {
			seen[id] = true
		}
		addCause(seen, p.Cause)
	}
	delete(seen, inventory.EntityID{})
	out := make([]inventory.EntityID, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	return out
}

// addCause lists the root of a cause and the object of its change.
func addCause(seen map[inventory.EntityID]bool, c *rootcause.CauseRecord) {
	if c == nil {
		return
	}
	seen[c.Root] = true
	if c.Change != nil {
		seen[c.Change.Entity] = true
	}
}
