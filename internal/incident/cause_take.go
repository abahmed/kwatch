package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// takeCause adopts the cause of a placement. A grouped incident speaks for
// several nodes and keeps none.
func (p *Incident) takeCause(now time.Time, where placement) {
	p.ProCause = p.ProCause || where.proCause
	if where.held != nil {
		p.held = where.held
	}
	switch {
	case p.Grouped():
	case where.cause != nil:
		p.held = nil
		if wasAnnounced(p) && settledByCheck(p.Cause, where.cause) {
			p.Pending.MarkRevised(now)
		}
		p.setCause(now, where.cause, whyCauseOf(where.toldGone))
		p.CauseUnclear = false
	case staleInsideCause(p, where):
		p.setCause(now, nil, whyCauseStale)
		p.CauseUnclear = where.unclear
		p.Pending.reshaped = true
	case outlivedCause(now, p, where):
		p.setCause(now, nil, whyCauseOutlived)
		p.CauseUnclear = where.unclear
	case p.Cause == nil && where.unclear:
		p.CauseUnclear = true
	}
}

// settledByCheck reports a cause told beside a rival that now stands
// alone because kwatch checked it: the thread asked the reader to choose,
// and is owed the answer. A tie that ends any other way is a re-rank.
func settledByCheck(from, to *rootcause.CauseRecord) bool {
	return from != nil && from.Rival != nil && to.Rival == nil &&
		from.Root == to.Root &&
		slices.ContainsFunc(to.Proof, func(p rootcause.Proof) bool {
			return p.Supports && explain.CheckProof(p.Code)
		})
}

// outliveAfter is how long a failure goes on after the root of its cause
// recovered before that root is no longer its cause. It is longer than
// the kubelet's longest wait between two starts (5 minutes), so what the
// root broke had the time to come back.
const outliveAfter = 10 * time.Minute

// outlivedCause reports a failure that outlived its cause: the root told
// recovered outliveAfter ago, no solve names a cause any more, and the
// failure is still there. Keeping the cause would send people to an
// object that works. Nothing is sent: the thread hears of it when another
// cause is found or in the next update.
func outlivedCause(now time.Time, p *Incident, where placement) bool {
	return p.Cause != nil && where.cause == nil && where.toldGone &&
		p.Cause.Root != where.root &&
		now.Sub(p.toldRootSeen) >= outliveAfter && !where.restoring()
}

// staleInsideCause reports a cause in the root's own settings, read
// from an answer a later one contradicts (explain.RefutableRow), that a
// new solve of the same root no longer states: a probe that was refused
// while the app started now gets an HTTP status. Keeping it would go on
// blaming a probe port the evidence no longer blames.
func staleInsideCause(p *Incident, where placement) bool {
	return p.Cause != nil && where.root == p.Root &&
		p.Cause.Root == p.Root &&
		explain.RefutableRow(p.Cause.Rule) && !where.restoring()
}

// restoring is holdRestored, false when nothing set it.
func (w placement) restoring() bool {
	return w.holdRestored != nil && w.holdRestored()
}
