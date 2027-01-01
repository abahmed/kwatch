package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// maxMergeRounds bounds how often one Solve widens its focus to merge
// with cached areas. Every round removes at least one cached area, so
// the bound only guards against a bug turning into a hang.
const maxMergeRounds = 64

// Solver explains snapshots incrementally. It caches each solved area
// and solves again only the areas a change can affect, so a steady
// cluster costs nothing and a storm is one solve per loop iteration.
//
// An area is stale when one of its inputs is dirty: an input is an
// entity the walk went through upstream of the area's failures, or one
// whose findings decide which links the walk follows (an autoscaler is
// followed only once it fails), so the failures are exactly the
// dependents of that input. A walk that searched a whole kind (the
// handler of a finalizer) has the kind as an input, so a dirty entity of
// it, even a new one, makes the area stale. A new failure is
// solved on its own first; when one of its candidates is a candidate
// or an input of a cached area, both are solved again together,
// because the areas they form depend on each other. An area whose rules
// wait for a time is stale once it comes (revisit.go).
//
// A Solver is not safe for concurrent use. It does no I/O.
type Solver struct {
	areas []solvedArea
	// crowd is the followers of the last Solve (crowd.go).
	crowd crowd
	// findings are those of the last Solve (movedFindings).
	findings map[inventory.EntityID][]detection.Finding
	// Contained, when set, is told about each group of failures whose
	// explanation panicked and was set aside (quarantine.go).
	Contained func(failures []inventory.EntityID, reason any)
}

// solvedArea is one cached area and the indexes staleness reads.
type solvedArea struct {
	area Area
	// inputs are the area's failures and walked entities.
	inputs map[inventory.EntityID]bool
	// keys are the failures and the candidates the area considered;
	// two areas sharing a key must be solved together.
	keys map[inventory.EntityID]bool
	// revisit is when a waiting rule decides, zero for never.
	revisit time.Time
}

// NewSolver builds a solver with an empty cache.
func NewSolver() *Solver { return &Solver{} }

// Solve explains the failures of s that dirty can affect and returns
// the areas it solved again; cached areas that stayed valid are not
// returned. dirty lists the entities whose health, relations, notes or
// changes moved since the last Solve. The snapshot's Focus is ignored.
func (sv *Solver) Solve(s Snapshot, dirty []inventory.EntityID) []Area {
	every, moved := failures(s.Findings), idSet(dirty)
	movedPeers(s.Model, sv.movedFindings(s.Findings, moved), dirty, moved)
	movedWithUnits(s.Model, moved)
	s.crowd = crowdsOf(s, every)
	follow := s.crowd.followedBy(sv.crowd, moved)
	sv.crowd = s.crowd
	failing := idSet(s.crowd.without(every))
	focus := map[inventory.EntityID]bool{}
	sv.dropStale(s.Now, moved, failing, focus)
	for id := range failing {
		if !sv.covers(id) {
			focus[id] = true
		}
	}
	var fresh []solvedArea
	var aside [][]inventory.EntityID
	for round := 0; len(focus) > 0 && round < maxMergeRounds; round++ {
		s.Focus = sortedKeys(focus)
		solved, broken := sv.explain(&s)
		aside = append(aside, broken...)
		fresh = solvedAreas(solved)
		if !sv.mergeOverlapping(fresh, failing, focus) {
			break
		}
	}
	fresh = append(fresh, solvedAreas(Explanation{
		Areas: unexplainedAreas(aside, failing, focus)})...)
	out := make([]Area, 0, len(fresh))
	for _, a := range sv.areas {
		if area, ok := follow.movedOf(a.area); ok {
			out = append(out, area)
		}
	}
	sv.areas = append(sv.areas, fresh...)
	for _, a := range fresh {
		out = append(out, follow.widen(a.area))
	}
	return out
}

// Areas returns every cached area, solved now or earlier.
func (sv *Solver) Areas() []Area {
	out := make([]Area, 0, len(sv.areas))
	for _, a := range sv.areas {
		out = append(out, a.area)
	}
	return out
}

// dropStale removes the areas with a dirty input, a failure that no
// longer fails or a deadline that has come, and adds their remaining
// failures to focus.
func (sv *Solver) dropStale(
	now time.Time, dirty, failing, focus map[inventory.EntityID]bool,
) {
	kept := sv.areas[:0]
	for _, a := range sv.areas {
		if !a.due(now) && !a.stale(dirty, failing) {
			kept = append(kept, a)
			continue
		}
		a.addFailures(failing, focus)
	}
	sv.setAreas(kept)
}

// setAreas keeps kept, which filters sv.areas in place, and clears the
// slots past it so the dropped areas can be collected.
func (sv *Solver) setAreas(kept []solvedArea) {
	clear(sv.areas[len(kept):])
	sv.areas = kept
}

// mergeOverlapping drops the cached areas that share a key with a
// fresh area and adds their failures to focus. It reports whether it
// dropped any, so the caller solves the wider focus again.
func (sv *Solver) mergeOverlapping(
	fresh []solvedArea, failing, focus map[inventory.EntityID]bool,
) bool {
	merged := false
	kept := sv.areas[:0]
	for _, cached := range sv.areas {
		if !overlapsAny(cached, fresh) {
			kept = append(kept, cached)
			continue
		}
		cached.addFailures(failing, focus)
		merged = true
	}
	sv.setAreas(kept)
	return merged
}

// covers reports whether a cached area explains the failure.
func (sv *Solver) covers(id inventory.EntityID) bool {
	for _, a := range sv.areas {
		if containsID(a.area.Failures, id) {
			return true
		}
	}
	return false
}

// stale reports whether a change can affect the cached area.
func (a solvedArea) stale(dirty, failing map[inventory.EntityID]bool) bool {
	for _, id := range a.area.Failures {
		if !failing[id] {
			return true
		}
	}
	for id := range dirty {
		if a.inputs[id] || a.inputs[scanOf(id.Kind)] {
			return true
		}
	}
	return false
}

// addFailures adds the area's failures that still fail to focus.
func (a solvedArea) addFailures(
	failing, focus map[inventory.EntityID]bool,
) {
	for _, id := range a.area.Failures {
		if failing[id] {
			focus[id] = true
		}
	}
}

// overlapsAny reports whether a fresh area considered a candidate the
// cached area also considered or walked through: that candidate may now
// explain the cached failures too.
func overlapsAny(cached solvedArea, fresh []solvedArea) bool {
	for _, f := range fresh {
		for id := range f.keys {
			if cached.keys[id] || cached.inputs[id] {
				return true
			}
		}
	}
	return false
}

// solvedAreas indexes the areas of one explanation.
func solvedAreas(e Explanation) []solvedArea {
	out := make([]solvedArea, 0, len(e.Areas))
	for _, area := range e.Areas {
		out = append(out, solvedArea{
			area: area, inputs: idSet(area.Inputs), keys: keysOf(area),
			revisit: e.Revisit,
		})
	}
	return out
}

// keysOf lists the failures of an area and every candidate it
// considered, chosen or rejected.
func keysOf(area Area) map[inventory.EntityID]bool {
	keys := idSet(area.Failures)
	for _, c := range area.Trace.Candidates {
		keys[c.Root] = true
	}
	for _, r := range area.Trace.Rejected {
		keys[r.Root] = true
	}
	return keys
}

func idSet(ids []inventory.EntityID) map[inventory.EntityID]bool {
	out := make(map[inventory.EntityID]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}
