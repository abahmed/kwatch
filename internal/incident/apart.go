package incident

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A split: the last failures of an announced incident left it for causes
// of their own while they still failed, and they went to more than one
// place or to a place its story does not move to (moveEmpty), with none
// of its failures recovered since people last heard of it. The
// incident then ends after its hold, as one that recovered would, but
// nothing recovered: it resolves with ReasonApart, says where its
// failures went, and is not watched as a recovery (no fix confirmed).
// When those failures recovered in the meantime, the end is a recovery
// after all and resolves as one.

// markApart records where the failures of p went (movedTo) as its last
// one leaves it. One of whose failures recovered since people last heard
// ends as a recovery: most of it may have recovered.
func (p *Incident) markApart() {
	if p.Moved.recovered {
		p.Moved.Apart = nil
		return
	}
	p.Moved.Apart = append([]inventory.EntityID(nil), p.movedTo...)
}

// apartRoots are the roots p's failures went to when it split that still
// have a failing incident.
func (m *Manager) apartRoots(p *Incident) []inventory.EntityID {
	var out []inventory.EntityID
	for _, root := range p.Moved.Apart {
		if m.hasFailure(root) {
			out = append(out, root)
		}
	}
	return out
}

// endsApart reports a p that split, at least one of whose failures still
// fails where it went.
func (m *Manager) endsApart(p *Incident) bool {
	return len(p.Members) == 0 && len(m.apartRoots(p)) > 0
}

// EndedApart reports a resolved p whose last resolve was a split, as its
// timeline says: nothing of it was fixed.
func (p *Incident) EndedApart() bool {
	if p.State != Resolved {
		return false
	}
	for i := len(p.Timeline) - 1; i >= 0; i-- {
		if why, ok := strings.CutPrefix(p.Timeline[i].Text,
			"resolved: "); ok {
			return why == string(ReasonApart)
		}
	}
	return false
}
