package incident

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// namedSignatures are the failure signatures an open incident is rooted
// at. The solver keeps the failures that still share one of those errors
// together with fewer workloads than it took to name it
// (explain.Snapshot.Named): one workload that says something else for a
// while does not split the others from the incident they are told in.
// Nil when there is none.
func (m *Manager) namedSignatures() map[inventory.EntityID]bool {
	var out map[inventory.EntityID]bool
	for _, p := range m.incidents {
		if p.State == Resolved || p.Root.Kind != explain.KindFailureSignature {
			continue
		}
		if out == nil {
			out = map[inventory.EntityID]bool{}
		}
		out[p.Root] = true
	}
	return out
}
