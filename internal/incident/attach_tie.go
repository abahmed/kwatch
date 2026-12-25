package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// edgesOutIncumbent reports a new cause that only ties with the root of
// the announced incident the finding already belongs to. The first
// minutes of an incident are when the picture forms and a better cause
// may still replace the first one (explain.TemporalExclusion); after
// that, a solver that finds the old root a rival within the margin, or
// one that explains the failures as well or better through the same
// row, has only re-ranked. A re-rank is not a new cause: the finding
// stays, so a peer that edges ahead every few hours does not move the
// incident, re-announce it or page again.
//
// Two causes the reader was already told fit alike stay as told from the
// first minute: which of them scores a little higher now is no news.
func (m *Manager) edgesOutIncumbent(
	now time.Time, previous string, where placement,
) bool {
	p := m.incidents[previous]
	if p == nil || !wasAnnounced(p) || where.cause == nil {
		return false
	}
	if now.Sub(p.Announced) <= explain.TemporalExclusion {
		return swapsTie(p.Cause, where.cause)
	}
	if rival := where.cause.Rival; rival != nil && p.statesRoot(rival.Root) {
		return true
	}
	return slices.ContainsFunc(where.outscored, p.statesRoot)
}

// swapsTie reports two causes that each name the other as the rival that
// fits as well.
func swapsTie(told, to *rootcause.CauseRecord) bool {
	return told != nil && told.Rival != nil && to.Rival != nil &&
		told.Rival.Root == to.Root && to.Rival.Root == told.Root
}

// statesRoot reports whether root is what the incident is rooted at, or
// the root of the cause it states.
func (inc *Incident) statesRoot(root inventory.EntityID) bool {
	return root == inc.Root || (inc.Cause != nil && inc.Cause.Root == root)
}
