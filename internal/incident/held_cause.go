package incident

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// heldCause is a cause kwatch held back because a kind it depends on is
// unreadable. It states nothing, but what it says of the root's own
// state is observed: a webhook that cannot be called blocks creates
// whoever the unreadable kind may blame, so the page that follows from
// it stays.
type heldCause struct {
	root inventory.EntityID
	rule string
	mode detection.Mode
}

// blamedWebhook is the cause a page rule reads: the stated one, else
// the one held back.
func blamedWebhook(p *Incident) *heldCause {
	if p.Cause != nil {
		return &heldCause{root: p.Cause.Root, rule: p.Cause.Rule,
			mode: p.Cause.Mode}
	}
	return p.held
}
