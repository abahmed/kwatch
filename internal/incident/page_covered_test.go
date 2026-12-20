package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// pagedRoot is an open, announced page whose findings include the node n1
// and whose root is a workload: the node was blamed on it.
func pagedRoot(t *testing.T) (*rig, *Incident) {
	t.Helper()
	r := newRig(t, Config{Verifiable: func(k inventory.Kind) bool {
		return k != kube.KindDeployment
	}})
	r.m.model = r.model
	node := nodeDown()
	root := &Incident{ID: "root", State: Open, Tier: Page,
		Root:      inventory.CoreID(kube.KindDeployment, "batch", "ingest"),
		Announced: at(0), Delivery: Delivery{paged: true},
		Members: map[detection.Key]detection.Finding{node.Key(): node}}
	r.m.incidents[root.ID] = root
	return r, root
}

// A new page for the root an open page already holds is the same outage
// with the explanation moved: it goes to chat.
func TestPageIsHeldForARootAnOpenPageAlreadyHolds(t *testing.T) {
	r, _ := pagedRoot(t)
	p := &Incident{ID: "new", State: Open, Tier: Page,
		Root: nodeDown().Entity, Opened: at(time.Hour)}
	r.m.incidents[p.ID] = p

	r.m.holdSiblingPage(p, at(time.Hour))

	assert.Equal(t, Notify, p.Tier)
	assert.True(t, p.Delivery.PageHeld())
}

// A failure no paged incident holds still pages.
func TestPageIsNotHeldForAnUncoveredRoot(t *testing.T) {
	r, _ := pagedRoot(t)
	other := inventory.CoreID(kube.KindNode, "", "n9")
	p := &Incident{ID: "new", State: Open, Tier: Page, Root: other,
		Opened: at(time.Hour)}
	r.m.incidents[p.ID] = p

	r.m.holdSiblingPage(p, at(time.Hour))

	assert.Equal(t, Page, p.Tier)
	assert.False(t, p.Delivery.PageHeld())
}

// A page held for a covered root is not released to page again while the
// page that covers it is open at the pagers.
func TestCoveredRootIsPagedBesideWhileItsPageIsOpen(t *testing.T) {
	r, _ := pagedRoot(t)
	p := &Incident{ID: "new", State: Open, Tier: Notify,
		Root: nodeDown().Entity, Announced: at(time.Hour)}
	r.m.incidents[p.ID] = p

	assert.True(t, r.m.pagedBeside(p))

	p.Root = inventory.CoreID(kube.KindNode, "", "n9")
	assert.False(t, r.m.pagedBeside(p), "an uncovered root is not beside")
}

// While the root of the open page is readable, its explanation stands and
// a new page for a member is judged by the ordinary rules.
func TestPageIsNotHeldWhileTheCoveringRootIsReadable(t *testing.T) {
	r, _ := pagedRoot(t)
	r.m.cfg.Verifiable = func(inventory.Kind) bool { return true }
	p := &Incident{ID: "new", State: Open, Tier: Page,
		Root: nodeDown().Entity, Opened: at(time.Hour)}
	r.m.incidents[p.ID] = p

	r.m.holdSiblingPage(p, at(time.Hour))

	assert.Equal(t, Page, p.Tier)
	assert.False(t, r.m.pagedBeside(p))
}
