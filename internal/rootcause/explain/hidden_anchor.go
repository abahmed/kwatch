package explain

import (
	"sort"

	"github.com/abahmed/kwatch/internal/inventory"
)

// heldCauses picks, among the candidates capped for an unreadable kind
// a row depends on, those that cover failures nothing stated covers,
// best first, each failure once. The cap lowers what is said, not what
// belongs together: the failures a held cause covered stay one group,
// as they were when it was stated. Failures a workload is blamed for
// itself count as covered by nothing.
func (v *view) heldCauses(
	uncovered []inventory.EntityID, stated []Cause, ranked []scored,
) []Cause {
	left := idSet(uncovered)
	for _, cause := range stated {
		if cause.Row == RuleSelf {
			for _, covered := range cause.Covers {
				left[covered] = true
			}
		}
	}
	var out []Cause
	for _, s := range v.blindBest(ranked) {
		covers := claim(s, left)
		if len(covers) == 0 {
			continue
		}
		cause := v.causeOf(s)
		cause.Covers = covers
		out = append(out, cause)
	}
	return out
}

// blindBest lists the blind candidates, the one that scored best before
// the cap first.
func (v *view) blindBest(ranked []scored) []scored {
	var blind []scored
	for _, s := range ranked {
		if _, ok := v.blind[s.c.id]; ok {
			blind = append(blind, s)
		}
	}
	sort.SliceStable(blind, func(i, j int) bool {
		return v.blind[blind[i].c.id].raw > v.blind[blind[j].c.id].raw
	})
	return blind
}

// claim takes from left the failures s covers.
func claim(s scored, left map[inventory.EntityID]bool) []inventory.EntityID {
	var covers []inventory.EntityID
	for _, effect := range sortedKeys(s.c.covers) {
		if left[effect] {
			covers = append(covers, effect)
			delete(left, effect)
		}
	}
	return covers
}
