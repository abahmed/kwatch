package incident

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Node outages are paged once. Nodes that fail in the same minute are
// joined into one incident (node_group.go) when the solver names them
// alike; when it names the same outage by a node for one look and by a
// zone for the next, two incidents settle a few seconds apart. The
// second one is told to chat and holds its page: the first page already
// says the nodes are down.

// outageSibling is another node outage that already paged and opened
// within one settle of p, or nil.
func (m *Manager) outageSibling(p *Incident) *Incident {
	if !nodeFamily(p.Root.Kind) {
		return nil
	}
	for _, id := range m.sortedIDs() {
		o := m.incidents[id]
		if o != p && nodeFamily(o.Root.Kind) && o.State != Resolved &&
			wasAnnounced(o) && o.Tier == Page &&
			absGap(p.Opened, o.Opened) <= m.cfg.Settle {
			return o
		}
	}
	return nil
}

// pagedCover is an open, announced incident at the page tier, other
// than p, whose root kwatch cannot read now (rootBlind) and that already
// holds or held p's root: the root is a member,
// or its last note on the timeline says it failed there (it moved on,
// it did not recover).
// The page of that failure went out with it. A new incident for it
// opens when the explanation moved the root (the node its pods ran on,
// after the workload it was blamed on could no longer be read), not
// because the failure is new. A root that recovered from it, or that no
// paged incident ever held, is not covered.
func (m *Manager) pagedCover(p *Incident) *Incident {
	for _, id := range m.sortedIDs() {
		o := m.incidents[id]
		if o != p && wasAnnounced(o) && o.Tier == Page &&
			m.rootBlind(o) && o.holds(p.Root) {
			return o
		}
	}
	return nil
}

// rootBlind reports an incident whose root kwatch cannot read now: its
// explanation moves to what the root was blamed on or what it ran on, so
// a new incident there is the same failure, not a new one. While the
// root is readable the explanation stands, and a root that is in
// another incident is judged by the ordinary rules.
func (m *Manager) rootBlind(o *Incident) bool {
	return m.cfg.Verifiable != nil && !m.cfg.Verifiable(o.Root.Kind)
}

// holds reports a member on id, or a timeline whose last word about id
// is that it failed here and not that it recovered: a member that left
// while its object still failed moved on with its failure.
func (inc *Incident) holds(id inventory.EntityID) bool {
	for _, f := range inc.Members {
		if f.Entity == id {
			return true
		}
	}
	held := false
	for _, ev := range inc.Timeline {
		if ev.Entity != nil && *ev.Entity == id {
			held = ev.StillFailing ||
				!strings.HasPrefix(ev.Text, RecoveredPrefix)
		}
	}
	return held
}

// absGap is the distance between two times.
func absGap(a, b time.Time) time.Duration {
	if d := a.Sub(b); d >= 0 {
		return d
	}
	return b.Sub(a)
}

// holdSiblingPage holds the page of a node outage whose sibling paged,
// and of an incident whose root an open page already covers.
func (m *Manager) holdSiblingPage(p *Incident, now time.Time) {
	if p.Tier != Page || p.Delivery.PageHeld() {
		return
	}
	if o := m.outageSibling(p); o != nil {
		p.Delivery.HoldAtNotify()
		m.setTier(p, Notify, now, "page held: same outage")
		p.note(now, "same outage as "+describe(o.Root)+", already paged")
		return
	}
	if o := m.pagedCover(p); o != nil {
		p.Delivery.HoldAtNotify()
		m.setTier(p, Notify, now, "page held: already paged")
		p.note(now, describe(p.Root)+" is part of "+describe(o.Root)+
			", already paged")
	}
}
