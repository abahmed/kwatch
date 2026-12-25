package explain

import (
	"sort"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// maxQuarantined bounds how many failing workloads one solve sets aside.
// A fault that more of them trigger is not about single objects.
const maxQuarantined = 8

// explain is Explain with a panic kept to the failures that cause it. A
// solve reads every active failure, so without this one object that
// trips a bug would fail each solve for as long as it fails, and nothing
// else in the cluster would get an incident. The failures behind the
// panic are set aside with the rest of their workload: their findings
// leave s, and they are returned for unexplainedAreas, so people still
// hear that they fail. A panic that cannot be pinned down goes on to the
// caller.
func (sv *Solver) explain(
	s *Snapshot,
) (out Explanation, aside [][]inventory.EntityID) {
	out, reason := tryExplain(*s)
	for reason != nil {
		group := culprit(*s)
		if len(group) == 0 || len(aside) == maxQuarantined {
			panic(reason)
		}
		s.Findings = withoutFindings(s.Findings, group)
		aside = append(aside, group)
		if sv.Contained != nil {
			sv.Contained(group, reason)
		}
		out, reason = tryExplain(*s)
	}
	return out, aside
}

// tryExplain runs Explain and returns what it panicked with, or nil.
func tryExplain(s Snapshot) (out Explanation, reason any) {
	defer func() { reason = recover() }()
	return Explain(s), nil
}

// culprit finds the workload whose failures make Explain panic: the
// last one of the shortest run of workloads, in key order, that still
// panics. The search halves the run each time, so it takes a handful of
// solves even in a storm. It is empty when no failure is to blame.
func culprit(s Snapshot) []inventory.EntityID {
	groups := workloadGroups(s)
	n := sort.Search(len(groups)+1, func(n int) bool {
		probe := s
		probe.Findings = map[inventory.EntityID][]detection.Finding{}
		for _, group := range groups[:n] {
			for _, id := range group {
				probe.Findings[id] = s.Findings[id]
			}
		}
		_, reason := tryExplain(probe)
		return reason != nil
	})
	if n == 0 || n > len(groups) {
		return nil
	}
	return groups[n-1]
}

// workloadGroups are the entities with findings by workload, in key
// order.
func workloadGroups(s Snapshot) [][]inventory.EntityID {
	v := newView(s)
	byOwner := map[inventory.EntityID][]inventory.EntityID{}
	for _, id := range sortedKeys(s.Findings) {
		owner := v.workloadOf(id)
		byOwner[owner] = append(byOwner[owner], id)
	}
	out := make([][]inventory.EntityID, 0, len(byOwner))
	for _, owner := range sortedKeys(byOwner) {
		out = append(out, byOwner[owner])
	}
	return out
}

// withoutFindings copies findings without those of group.
func withoutFindings(
	findings map[inventory.EntityID][]detection.Finding,
	group []inventory.EntityID,
) map[inventory.EntityID][]detection.Finding {
	drop := idSet(group)
	out := make(map[inventory.EntityID][]detection.Finding, len(findings))
	for id, found := range findings {
		if !drop[id] {
			out[id] = found
		}
	}
	return out
}

// unexplainedAreas are the failures of each group in focus, one area
// per group, without a cause.
func unexplainedAreas(
	groups [][]inventory.EntityID, failing,
	focus map[inventory.EntityID]bool,
) []Area {
	var out []Area
	for _, group := range groups {
		var own []inventory.EntityID
		for _, id := range group {
			if failing[id] && focus[id] {
				own = append(own, id)
			}
		}
		if len(own) > 0 {
			out = append(out, Area{
				Failures: own, Unexplained: own, Inputs: own})
		}
	}
	return out
}
