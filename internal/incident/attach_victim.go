package incident

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// blamesFellowVictim reports a failure now blamed on another object that
// fails in the same announced incident: db crashes, mid stops because of
// db and front because of mid. A step in the middle comes up for some
// seconds between two crashes, and the end of the chain is then blamed
// on it alone. That is the same story while its root still fails, and
// not a second incident.
func (m *Manager) blamesFellowVictim(
	previous string, s detection.Finding, where placement,
) bool {
	p := m.incidents[previous]
	if p == nil || !wasAnnounced(p) || p.Cause == nil ||
		where.cause == nil || where.root == p.Root ||
		m.failsAs(s.Entity, where.root) {
		return false
	}
	return m.toldRootFails(p, inventory.EntityID{}) &&
		m.failsInside(p, where.root)
}

// failsInside reports a member of p that is a failure of root's own.
func (m *Manager) failsInside(p *Incident, root inventory.EntityID) bool {
	for member, f := range p.Members {
		if !f.Symptom && !f.Advisory && m.failsAs(member.Entity, root) {
			return true
		}
	}
	return false
}
