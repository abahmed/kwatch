package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A message that goes out while the watches of what fails do not get
// through tells what was true when they broke. The failure was real, so
// it is told and not held back; but it may be over since, and nobody
// would hear of it before the watches come back, so the message says
// that and the cause records it.

// noteStale notes in p, before a message, the kinds of its failures when
// kwatch can observe none of them now, and drops the note once it can.
func (m *Manager) noteStale(p *Incident, action Action) {
	p.Unverified = slices.DeleteFunc(slices.Clone(p.Unverified),
		rootcause.IsNoReports)
	if action == Resolve {
		return
	}
	names := m.staleMembers(p)
	if len(names) == 0 {
		return
	}
	p.Unverified = rootcause.MergeUnverified(p.Unverified, names)
	if p.Cause != nil {
		cause := *p.Cause
		cause.Unverified = rootcause.MergeUnverified(
			cause.Unverified, names)
		p.Cause = &cause
	}
}

// staleMembers names what p's failures are about when no kind of them
// can be observed now; nil when one can.
func (m *Manager) staleMembers(p *Incident) []string {
	if m.cfg.Verifiable == nil {
		return nil
	}
	var names []string
	for _, f := range p.Members {
		if m.cfg.Verifiable(f.Entity.Kind) {
			return nil
		}
		names = append(names, rootcause.NoReportsOn(inventory.EntityID{
			Kind: f.Entity.Kind, Namespace: f.Entity.Namespace}))
	}
	return rootcause.MergeUnverified(names)
}
