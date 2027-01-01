package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// supersede closes p into target, which holds its failures now: p
// resolves as superseded at its next step. It is logged, and noted on
// p's timeline unless noted says the timeline already names where the
// failures went (revise wrote "X is now explained by" the same root).
func (p *Incident) supersede(now time.Time, target *Incident, noted bool) {
	p.SupersededBy, p.SupersededRoot = target.ID, target.Root
	if !noted {
		p.note(now, "cause revised: its failures moved to "+
			describe(target.Root))
	}
	logLifecycle(p, "supersede", "incident superseded",
		"by", target.ID, "root", target.Root.String())
}

// unsupersede cancels the supersede of p, if any, noting and logging
// why: p goes on by itself instead of closing into another incident.
// A split (Moved.Apart) is forgotten too: a failure is back in p.
func (p *Incident) unsupersede(now time.Time, why string) {
	p.Moved.Apart = nil
	if p.SupersededBy == "" {
		return
	}
	by := p.SupersededBy
	p.SupersededBy, p.SupersededRoot = "", inventory.EntityID{}
	p.note(now, "move cancelled: "+why)
	logLifecycle(p, "supersede", "incident supersede cancelled",
		"by", by, "why", why)
}

// Why a supersede was cancelled, as the timeline and the log say.
const (
	whyUnsupersedeRejoined = "a failure came back to it"
	whyUnsupersedeEnded    = "the incident it moved to ended first"
)
