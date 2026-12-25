package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// ownAnswer marks, among the causes told, that a message named a rule
// for what is wrong with the root itself.
const ownAnswer = "own:"

// ownAnswerOf is the rule that says what is wrong with p's root itself:
// a log line that names a taken port, a resolver of its own. "" without
// one: that the root changed is told by the change (causeOwnIdentity), and
// a rule about what fails around the root by what it spreads to. A change
// beside a setting, such as the creation of the root, takes nothing away.
func ownAnswerOf(p *Incident) string {
	c := p.Cause
	if c == nil || c.Root != p.Root ||
		c.Rule == explain.RuleOwnChange || !explain.SelfRule(c.Rule) {
		return ""
	}
	switch rootcause.CertaintyOf(c) {
	case rootcause.LevelHigh, rootcause.LevelLikely:
		return c.Rule
	}
	return ""
}

// answers reports a cause that answers a thread told "Cause not found
// yet": what is wrong with the root itself is known now and no message
// named a cause before. It is news once.
func answers(p *Incident) bool {
	return p.causes.known && p.causes.last == "" &&
		ownAnswerOf(p) != "" &&
		!slices.Contains(p.causes.told, causeHash(ownAnswer))
}
