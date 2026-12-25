package compose

import "github.com/abahmed/kwatch/internal/rootcause/explain"

// standingDefect are the rules that say what is wrong with an object since
// the day it was made: a Service that exposes its port over UDP, a store
// that is full. That it was created lately says when, never why, so the
// lead gives the defect. An edit that introduced the defect stays the
// better lead: it says what to undo.
var standingDefect = map[string]bool{
	explain.RuleServiceProtocolMismatch:     true,
	explain.RuleServiceNameIsAddress:        true,
	explain.RuleServiceFamilyMismatch:       true,
	explain.RuleServiceTargetPortUnlistened: true,
	explain.RuleStoreRefuses:                true,
	"scheduler-names-claim":                 true,
}
