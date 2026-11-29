package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// titleSet is what a problem title was written for beyond its key:
// the failing members, the root and the outages merged into it. The
// key leaves out who fails, so a member that joins with a reason the
// title already names, or one that left for another incident, would
// otherwise keep a title written for another set of objects.
type titleSet struct {
	root    inventory.EntityID
	merged  []inventory.EntityID
	members map[detection.Key]bool
}

// titleSetOf is the title set of p as it stands.
func titleSetOf(p *Incident) *titleSet {
	out := &titleSet{root: p.Root,
		merged:  slices.Clone(p.Merged),
		members: make(map[detection.Key]bool, len(p.Members))}
	for key, s := range p.Members {
		if !s.Advisory {
			out.members[key] = true
		}
	}
	return out
}

// regrouped reports a member set or root other than the one p's title
// was written for: a failing member that joined, one that now belongs
// to another incident, another root, or another set of merged
// outages. A member that left without joining another incident
// recovered or was deleted: it drops out and keeps the title (see
// noteProblem). An incident never titled in this session has no set
// and is decided by its key alone.
func (m *Manager) regrouped(p *Incident) bool {
	was := p.Pending.titledFor
	if was == nil {
		return false
	}
	if was.root != p.Root || !slices.Equal(was.merged, p.Merged) {
		return true
	}
	for key, s := range p.Members {
		if !s.Advisory && !was.members[key] {
			return true
		}
	}
	for key := range was.members {
		if _, kept := p.Members[key]; kept {
			continue
		}
		if holder, placed := m.byMember[key]; placed && holder != p.ID {
			return true
		}
	}
	return false
}
