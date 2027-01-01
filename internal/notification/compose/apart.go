package compose

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// apartSignature names an incident rooted at another shared error: its
// name is normalised error words, not an object (see movedLead).
const apartSignature = "workloads failing with another error"

// apartNote is the close of an incident that split: its failures left
// it for causes of their own while they still failed. Like movedNote it
// claims nothing is healthy; it names the incidents that hold them now.
func apartNote(f caseFacts) []sentence {
	out := []sentence{{part: partLead, text: "Split: the failures of " +
		"this incident" + f.clusterTag() + " now have their own causes " +
		"and are not resolved."}}
	if where := apartWhere(f.p.Moved.Apart); where != "" {
		out = append(out, sentence{part: partFollowUp, text: where})
	}
	return out
}

// apartWhere names the incidents that hold the failures now: "They are
// now part of the incidents of service-a and service-b in shop." Empty
// when none is known.
func apartWhere(roots []inventory.EntityID) string {
	if len(roots) == 0 {
		return ""
	}
	noun := "the incident of "
	if len(roots) > 1 {
		noun = "the incidents of "
	}
	return "They are now part of " + noun + apartNames(roots) + "."
}

// apartNames lists roots as people read them: workloads by name, with
// their namespace once when they share one, and another shared error as
// the workloads that fail with it.
func apartNames(roots []inventory.EntityID) string {
	names := make([]string, len(roots))
	place, shared := onePlace(roots)
	for i, id := range roots {
		switch {
		case id.Kind == explain.KindFailureSignature:
			names[i] = apartSignature
		case shared:
			names[i] = shortName(id)
		default:
			names[i] = shortName(id) + movedPlace(id)
		}
	}
	return joinAnd(names, incident.MaxGroupMembers) + place
}

// onePlace is " in shop" when every root is an object of that one
// namespace, and whether they are.
func onePlace(roots []inventory.EntityID) (string, bool) {
	for _, id := range roots {
		if id.Namespace == "" || id.Namespace != roots[0].Namespace ||
			id.Kind == explain.KindFailureSignature {
			return "", false
		}
	}
	return movedPlace(roots[0]), true
}
