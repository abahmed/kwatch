package incident

import (
	"time"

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
		p.setCause(now, where.cause, whyCauseOf(where.toldGone))
		p.CauseUnclear = false
	case staleInsideCause(p, where):
		p.setCause(now, nil, whyCauseStale)
		p.CauseUnclear = where.unclear
		p.Pending.reshaped = true
	case p.Cause == nil && where.unclear:
		p.CauseUnclear = true
	}
}

// staleInsideCause reports a cause in the root's own settings, read
// from an answer a later one contradicts (explain.RefutableRow), that a
// new solve of the same root no longer states: a probe that was refused
// while the app started now gets an HTTP status. Keeping it would go on
// blaming a probe port the evidence no longer blames.
func staleInsideCause(p *Incident, where placement) bool {
	return p.Cause != nil && !where.holdRestored &&
		where.root == p.Root && p.Cause.Root == p.Root &&
		explain.RefutableRow(p.Cause.Rule)
}
