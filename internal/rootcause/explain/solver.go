package explain

import (
	"sort"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// Explain solves a snapshot: it groups the failures into connected
// areas and, for each, chooses a set of causes that covers them with a
// greedy, score-weighted set cover. It is a pure function of the
// snapshot.
func Explain(s Snapshot) Explanation {
	v := newView(s)
	every := s.crowd.without(failures(s.Findings))
	graph := v.chainGraph(every)
	all := focused(every, s.Focus)
	if s.Focus != nil {
		all = v.withApplied(graph.widen(all), every)
	}
	ranked := v.rank(v.candidates(all))
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].raw > ranked[j].raw
	})
	viable, rejected := splitViable(ranked, v.rejected)
	viable = v.extendChains(viable, graph, all)
	viable = v.deferClusterDNS(viable)
	viable = v.yieldToRelease(v.withoutHollowServices(
		v.yieldToUpstream(v.yieldToWorkload(viable))))
	var out Explanation
	for _, area := range areasOf(all, viable) {
		solved := v.solveArea(area, ranked, viable, rejected)
		solved.noteChain(graph)
		out.Areas = append(out.Areas, solved)
	}
	out.Revisit = v.revisit
	return out
}

// rank scores every candidate. Candidates that blame something other
// than the failures' own workloads go first: a workload is only its own
// cause when none of them explains its failures, and the self scorers
// read which failures they explained.
func (v *view) rank(cs *candidateSet) []scored {
	v.rejected = cs.rejected
	v.checked = cs.checked
	v.explainedBy = map[inventory.EntityID]bool{}
	v.explainedOutside = map[inventory.EntityID]bool{}
	v.noteBlast(cs)
	var ranked, selves []scored
	for _, id := range sortedKeys(cs.byID) {
		c := cs.byID[id]
		if c.isSelf() {
			continue
		}
		s := v.score(c)
		ranked = append(ranked, s)
		// A shared-factor suspect only says what the failures have in
		// common. It may lose them to specific causes and not be chosen,
		// so it must not use up the self row's "nothing upstream". A
		// cause vetoed as unseen still explains them from upstream.
		if (s.veto == "" || s.unseen) &&
			rootcause.AtLeast(s.confidence, ConfidenceFloor) &&
			!sharedFactorOnly(c) {
			v.noteExplained(c)
		}
	}
	for _, id := range sortedKeys(cs.byID) {
		if c := cs.byID[id]; c.isSelf() {
			selves = append(selves, v.score(c))
		}
	}
	return v.holdRivals(append(ranked, selves...))
}

// noteExplained marks the failures c explains, and those it explains
// from outside their own workload: a Job of a CronJob explains the
// CronJob's pods from within it.
func (v *view) noteExplained(c *candidate) {
	owner := rootcause.TopOwner(v.s.Model, c.id)
	for _, effect := range c.others() {
		v.explainedBy[effect] = true
		if v.workloadOf(effect) != owner {
			v.explainedOutside[effect] = true
		}
	}
}

// splitViable keeps candidates above the floor and not vetoed, and
// adds the others to the rejections with their reason.
func splitViable(
	ranked []scored, rejected map[inventory.EntityID]rejectNote,
) ([]scored, map[inventory.EntityID]rejectNote) {
	var viable []scored
	for _, s := range ranked {
		switch {
		case s.veto != "":
			rejected[s.c.id] = rejectNote{reason: s.veto, vetoed: true}
		case !rootcause.AtLeast(s.confidence, ConfidenceFloor):
			rejected[s.c.id] = rejectNote{
				reason: "confidence below the floor"}
		default:
			viable = append(viable, s)
			delete(rejected, s.c.id)
		}
	}
	return viable, rejected
}

// solveArea runs the set cover over one area.
func (v *view) solveArea(
	failures []inventory.EntityID, ranked, viable []scored,
	rejected map[inventory.EntityID]rejectNote,
) Area {
	area := Area{Failures: failures}
	inArea := map[inventory.EntityID]bool{}
	for _, f := range failures {
		inArea[f] = true
	}
	chosen, uncovered := setCover(inArea, viable)
	isChosen := map[inventory.EntityID]bool{}
	var unclear []scored
	for _, s := range chosen {
		isChosen[s.c.id] = true
		if v.unclearHelper(s.c, viable) {
			unclear = append(unclear, s)
			continue
		}
		area.Causes = append(area.Causes, v.causeOf(s))
	}
	held := v.holdUnclear(unclear, area.Causes, inArea, rejected)
	area.Unexplained = withHeld(uncovered, held)
	area.Held = append(v.heldCauses(uncovered, area.Causes, ranked),
		held...)
	for _, s := range viable {
		if !isChosen[s.c.id] && touches(s, inArea) &&
			len(area.Alternatives) < MaxAlternatives {
			area.Alternatives = append(area.Alternatives, v.causeOf(s))
		}
	}
	area.Trace = v.traceOf(ranked, inArea, rejected, isChosen)
	area.Unverified, area.Inputs = v.areaInputs(failures,
		area.Trace.Candidates)
	area.ChangeRefuted = v.refutedChanges(failures)
	return area
}

// areaInputs merges the unverified notes and walked entities of an
// area's failures. Each candidate the area weighed adds its dependents,
// which the scorers count, and what its scorers read (noteRead): one of
// them that recovers, fails or goes away changes the score.
func (v *view) areaInputs(
	failures []inventory.EntityID, candidates []Cause,
) ([]string, []inventory.EntityID) {
	var notes []string
	inputs := map[inventory.EntityID]bool{}
	for _, f := range failures {
		notes = append(notes, v.unverified[f]...)
		for _, id := range v.inputs[f] {
			inputs[id] = true
		}
	}
	for _, c := range candidates {
		for _, id := range v.dependents(c.Root) {
			inputs[id] = true
		}
		for _, id := range v.reads[c.Root] {
			inputs[id] = true
		}
	}
	return rootcause.MergeUnverified(notes), sortedKeys(inputs)
}

// focused keeps the failures a snapshot's Focus names; a nil Focus
// keeps them all.
func focused(
	all, focus []inventory.EntityID,
) []inventory.EntityID {
	if focus == nil {
		return all
	}
	wanted := map[inventory.EntityID]bool{}
	for _, id := range focus {
		wanted[id] = true
	}
	var out []inventory.EntityID
	for _, id := range all {
		if wanted[id] {
			out = append(out, id)
		}
	}
	return out
}

// setCover picks, while failures remain uncovered, the candidate that
// covers the most of them weighted by its score. Ties go to the higher
// score, then to the smaller key, so the result never
// depends on map order.
func setCover(
	inArea map[inventory.EntityID]bool, viable []scored,
) ([]scored, []inventory.EntityID) {
	uncovered := map[inventory.EntityID]bool{}
	for id := range inArea {
		uncovered[id] = true
	}
	specific := specificEffects(viable)
	var chosen []scored
	for len(uncovered) > 0 {
		best, gain := -1, 0.0
		for i, s := range viable {
			g := float64(coverGain(s, uncovered, specific)) * s.raw
			if g > gain || (g == gain && best >= 0 && g > 0 &&
				better(s, viable[best])) {
				best, gain = i, g
			}
		}
		if best < 0 {
			break
		}
		chosen = append(chosen, viable[best])
		claimCovered(viable[best], uncovered, specific)
	}
	return chosen, sortedKeys(uncovered)
}

// better breaks set-cover ties.
func better(a, b scored) bool {
	if a.raw != b.raw {
		return a.raw > b.raw
	}
	return inventory.CompareIDs(a.c.id, b.c.id) < 0
}

func countCovered(s scored, uncovered map[inventory.EntityID]bool) int {
	n := 0
	for effect := range s.c.covers {
		if uncovered[effect] {
			n++
		}
	}
	return n
}

// touches reports whether a candidate covers a failure of the area.
func touches(s scored, inArea map[inventory.EntityID]bool) bool {
	for effect := range s.c.covers {
		if inArea[effect] {
			return true
		}
	}
	return false
}

// sortedKeys returns a map's keys by canonical key.
func sortedKeys[T any](m map[inventory.EntityID]T) []inventory.EntityID {
	out := make([]inventory.EntityID, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	sortIDs(out)
	return out
}
