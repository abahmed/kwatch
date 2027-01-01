package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A reopen keeps the cause of the occurrence before it (reopen.go), and
// a solve that names no cause leaves a kept cause alone (takeCause). A
// cause that blames a change was found for the onset of that earlier
// occurrence, though: the change rules count a change only within the
// causal window before the failure began. A return that begins long
// after the change is no failure they would blame on it, so the first
// solve of the return judges the carried cause again (judgeCarried).

// ChangeTooOld reports a change of an object of kind, made at at, that
// the change rules no longer count for a failure that began at onset:
// made before the causal window (explain.DefaultWindow) or, for a
// ConfigMap or Secret that a run may read hours after the edit, before
// the exposure window (explain.ExposureWindow). An unknown time is
// never too old.
func ChangeTooOld(kind inventory.Kind, at, onset time.Time) bool {
	if at.IsZero() || onset.IsZero() {
		return false
	}
	window := explain.DefaultWindow
	if kind == kube.KindConfigMap || kind == kube.KindSecret {
		window = explain.ExposureWindow
	}
	return at.Before(onset.Add(-window))
}

// CauseTooOld reports a cause that blames a change too old for the
// failure as it began (Onset): no change rule would state it for it.
func (p Incident) CauseTooOld() bool {
	c := p.Cause
	return c != nil && c.Change != nil &&
		ChangeTooOld(c.Change.Entity.Kind, c.Change.At, p.Onset())
}

// judgeCarried judges a cause that a reopen carried over, once, with the
// first solve of the return. A cause that blames a change too old for
// the new onset gives way to what that solve found, unless the solve
// blames the same change again. A cause within the window stays, as any
// told cause does: the evidence of a return may lag its failure.
func (p *Incident) judgeCarried(now time.Time, where placement) {
	if !p.Pending.takeCarried() || !p.CauseTooOld() ||
		where.cause != nil && sameBlame(p.Cause, where.cause) {
		return
	}
	p.setCause(now, where.cause, whyCauseTooOld)
	p.Pending.reshaped = true
}
