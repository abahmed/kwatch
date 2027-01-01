package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// closedIncident is a resolved incident of a pod that first opened at
// opened, held by a fresh manager.
func closedIncident(opened time.Time) (*Manager, *Incident) {
	m := NewManager(Config{IDNonce: testNonce}, nil)
	p := &Incident{ID: "inc-a", Root: entity(kube.KindPod, "service-a"),
		State: Resolved, Tier: Notify, Opened: opened, Announced: opened,
		Resolved: opened.Add(20 * time.Minute),
		Members:  map[detection.Key]detection.Finding{}}
	m.incidents[p.ID] = p
	return m, p
}

// Every way back to open that moves Opened (reopen, reclaim, revive)
// keeps when the incident first opened, so an acknowledgement written
// for it before the move is not taken for an older one.
func TestReclaimAndReviveKeepTheFirstOpening(t *testing.T) {
	opened := at(0)
	back := at(30 * time.Minute)
	for name, move := range map[string]func(m *Manager, p *Incident){
		"reclaim": func(m *Manager, p *Incident) {
			m.reclaim(p, back, inventory.EntityID{Kind: kube.KindNode,
				Name: "node-a"})
		},
		"revive": func(m *Manager, p *Incident) { m.revive(p, back) },
	} {
		m, p := closedIncident(opened)
		move(m, p)
		assert.Equal(t, back, p.Opened, name)
		assert.Equal(t, opened, firstOpening(p), name)
		assert.Equal(t, opened, m.Export()[0].FirstOpened, name)
	}
}
