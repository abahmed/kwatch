package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/rootcause"
)

// setCause replaces the cause of p. When that changes what the cause
// blames (its rule, its root or the change it names), the change is
// noted on the timeline and logged from and to, with why: the page must
// not change its story without a word. Adopting a first cause is the
// diagnosis itself, which the announcement states: it is neither noted
// nor logged.
func (p *Incident) setCause(
	now time.Time, to *rootcause.CauseRecord, why string,
) {
	from := p.Cause
	p.Cause = to
	if from == nil || blamedBy(from) == blamedBy(to) {
		return
	}
	text := "cause dropped: " + why
	if to != nil {
		text = "cause changed to " + describe(to.Root) + ": " + why
	}
	p.note(now, text)
	logLifecycle(p, "cause", "incident cause changed",
		"from", causeName(from), "to", causeName(to), "why", why)
}

// blamedBy names what a cause blames: the rule, the root and the change.
// A cause solved again with new counts in its words is the same cause.
func blamedBy(c *rootcause.CauseRecord) string {
	if c == nil {
		return ""
	}
	key := c.Rule + "|" + c.Root.String()
	if c.Change != nil {
		key += "|" + c.Change.Entity.String() + "@" +
			c.Change.At.UTC().Format(time.RFC3339)
	}
	return key
}

// causeName is a cause as a log value: its rule and root, or "none".
func causeName(c *rootcause.CauseRecord) string {
	if c == nil {
		return "none"
	}
	return c.Rule + " " + describe(c.Root)
}

// Why a cause was replaced or dropped, as the timeline and the log say.
const (
	whyCauseResolved = "the failures were solved again"
	whyCauseStale    = "a later answer of the root contradicts it"
	whyCauseRefuted  = "the solver refuted the change it blamed"
)
