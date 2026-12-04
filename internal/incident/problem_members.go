package incident

import (
	"cmp"
	"maps"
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

// joined is the set that holds what s and other were written for: the
// members of both, the root and merged outages of other.
func (s *titleSet) joined(other *titleSet) *titleSet {
	out := &titleSet{root: other.root, merged: other.merged,
		members: maps.Clone(other.members)}
	for key := range s.members {
		out.members[key] = true
	}
	return out
}

// noteTitledMoved queues a new title for each live incident whose title
// was written for a failing member that another incident holds now. A
// member that recovered keeps the title (noteProblem); one that fails
// again later in another incident, or that a newer grouping placed
// there after a restart, is that incident's story, not this one's,
// even when nothing else about this incident changed.
func (m *Manager) noteTitledMoved() {
	for id, p := range m.incidents {
		was := p.Pending.titledFor
		if was == nil || p.State == Resolved {
			continue
		}
		for key := range was.members {
			_, kept := p.Members[key]
			if holder, placed := m.byMember[key]; !kept && placed &&
				holder != id {
				m.queueTitle(id)
				break
			}
		}
	}
}

// queueTitle marks incident id for a new problem title (TakeUntitled).
func (m *Manager) queueTitle(id string) {
	if m.untitled == nil {
		m.untitled = map[string]bool{}
	}
	m.untitled[id] = true
}

// titledKeys are the member keys p's title was written for, sorted and
// bounded like the saved members, for the record.
func titledKeys(p *Incident) []detection.Key {
	if p.Pending.titledFor == nil {
		return nil
	}
	out := slices.Collect(maps.Keys(p.Pending.titledFor.members))
	slices.SortFunc(out, func(a, b detection.Key) int {
		return cmp.Or(compareIDs(a.Entity, b.Entity),
			cmp.Compare(a.Reason, b.Reason))
	})
	return out[:min(len(out), maxSavedMembers)]
}

// restoredTitleSet is the title set a record was saved with; nil for a
// record saved before it was kept, whose members are its baseline
// (noteProblem).
func restoredTitleSet(r Record) *titleSet {
	if len(r.TitledFor) == 0 {
		return nil
	}
	out := &titleSet{root: r.Root, merged: slices.Clone(r.Merged),
		members: make(map[detection.Key]bool, len(r.TitledFor))}
	for _, key := range r.TitledFor {
		out.members[key] = true
	}
	return out
}
