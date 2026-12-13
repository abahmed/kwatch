package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A restored incident starts with no members and gets them back one by
// one while the restore grace lasts (grace.go, restore_rejoin.go). A
// title about a saved member that is not back yet is not about an
// object that left: it may come back a tick after the others. So until
// the grace ends such a member still counts as part of the story for
// the title check (subjectLeft), and the check of what is left open
// runs again when the grace ends. A saved member that came back and
// then recovered is not awaited any more.

// noteSavedBack records the saved members of p that failed again in
// this run, a container's pod with it. Only a restored incident has
// any; the record is bounded by its saved members.
func noteSavedBack(p *Incident) {
	if !p.restored || len(p.formerMembers) == 0 {
		return
	}
	for key, f := range p.Members {
		if f.Advisory {
			continue
		}
		for _, saved := range p.formerMembers {
			if saved != key.Entity && saved != podOfContainer(key.Entity) {
				continue
			}
			if p.Pending.savedBack == nil {
				p.Pending.savedBack = map[inventory.EntityID]bool{}
			}
			p.Pending.savedBack[saved] = true
		}
	}
}

// notBack are the saved members of p not back in this run.
func notBack(p *Incident) []inventory.EntityID {
	var out []inventory.EntityID
	for _, saved := range p.formerMembers {
		if !p.Pending.savedBack[saved] {
			out = append(out, saved)
		}
	}
	return out
}

// expectedBack reports id as a saved member of p not back yet, or the
// pod of one.
func expectedBack(p *Incident, id inventory.EntityID) bool {
	for _, saved := range notBack(p) {
		if saved == id || podOfContainer(saved) == id {
			return true
		}
	}
	return false
}

// expectedName reports a saved member of p not back yet that a title
// names name.
func expectedName(p *Incident, name string) bool {
	for _, saved := range notBack(p) {
		if name != "" && nameOf(saved) == name {
			return true
		}
	}
	return false
}

// subjectAfterGrace runs the title check that waited for the restore
// grace, once the grace is over: a saved member that did not come back
// left the story, and a title about it is written again, once.
func (m *Manager) subjectAfterGrace(p *Incident, now time.Time) {
	if !p.Pending.subjectDeferred || m.inGrace(p, now) {
		return
	}
	p.Pending.subjectDeferred = false
	if p.State == Resolved || !hasFailingMember(p) {
		return
	}
	if subjectLeft(p, false) {
		m.queueTitle(p.ID)
	}
}
