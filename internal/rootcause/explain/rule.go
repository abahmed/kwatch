package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// A Rule is a whole root cause in one place: which object it blames for
// which failure (Row), what must hold between the two (When), and what a
// message says of it (Says, About). Adding a cause is adding a Rule to
// the list of its area; the solver, the messages and the checks read it
// from there. The older rows of the table keep their conditions in the
// view and their words in the compose package.
type Rule struct {
	Row
	// When says whether cause, reached from effect over the row's link,
	// is broken in the way the rule means. It is asked only for a cause
	// of the row's kind. A rule with a When names no cause mode.
	When func(v *view, cause, effect inventory.EntityID) bool
	// Says follows the cause's name in a message: "is reported as not
	// accessible by its storage driver".
	Says string
	// Own marks a cause in the subject's own configuration: Says is then
	// a whole clause ("its memory limit is too low for normal use").
	Own bool
	// About is the category a Community message names, such as "a node
	// problem": one of the categories of the compose package.
	About string
}

// ModeHolds is the pseudo mode of a cause whose rule's When holds. Each
// rule has its own finer mode, "Holds.<rule name>".
const ModeHolds detection.Mode = "Holds"

// declared are the rules written as a Rule, in table order.
var declared []Rule

// declaredBy finds the rules with a When by the link that reaches them.
var declaredBy = map[LinkType][]Rule{}

// The rules are added at start and not in the declaration of
// propagation: a When may call anything of the view, the table included.
func init() {
	for _, rules := range [][]Rule{reportedFaultRules,
		nodeSetupRules, serviceChangedRules, slowRules} {
		declare(rules)
	}
	indexRows()
}

// declare adds rules to the propagation table.
func declare(rules []Rule) {
	for _, rule := range rules {
		if rule.When != nil {
			rule.Cause.Modes = []detection.Mode{rule.mode()}
			declaredBy[rule.Link] = append(declaredBy[rule.Link], rule)
		}
		declared = append(declared, rule)
		propagation = append(propagation, rule.Row)
	}
}

func (r Rule) mode() detection.Mode {
	return ModeHolds + "." + detection.Mode(r.Name)
}

// Rules returns the declared rules, for the packages that word them.
func Rules() []Rule { return append([]Rule(nil), declared...) }

// declaredModes are the modes of the declared rules that hold between id
// and effect.
func (v *view) declaredModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	var out []modeHealth
	for _, rule := range declaredBy[link] {
		if rule.Cause.Kind != AnyKind && rule.Cause.Kind != id.Kind ||
			!rule.When(v, id, effect) {
			continue
		}
		out = append(out, pseudoFailing(rule.mode())...)
	}
	return out
}

// rowsByLink holds the rows of each link in table order. The solver
// matches every cause it reaches against the table, so the cost of a
// rule is paid only where its link is walked.
var rowsByLink map[LinkType][]Row

func indexRows() {
	rowsByLink = map[LinkType][]Row{}
	for _, row := range propagation {
		rowsByLink[row.Link] = append(rowsByLink[row.Link], row)
	}
}
