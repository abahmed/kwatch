package explain

import (
	"testing"
	"time"
)

// Silent pulls blame their registry only after PullReasonWait. Nothing
// moves when that wait ends, so the cached area must expire by itself.
func TestSolverRevisitsAnAreaWhenItsWaitEnds(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, 3, backoffOnly)
	healthyPull(f, t0.Add(time.Minute))
	f.now = t0.Add(4 * time.Minute)
	sv := NewSolver()
	sv.Solve(f.snapshot(), nil)
	if sv.Due(f.now) {
		t.Fatal("due before the wait ends")
	}

	f.now = t0.Add(4 * PullReasonWait)
	if !sv.Due(f.now) {
		t.Fatal("not due after the wait")
	}
	sv.Solve(f.snapshot(), nil)

	got, _ := Explanation{Areas: sv.Areas()}.CauseOf(first)
	want, _ := f.explain().CauseOf(first)
	if got.Root != want.Root {
		t.Errorf("cached cause = %s, a fresh solve says %s",
			got.Root, want.Root)
	}
	if sv.Due(f.now.Add(time.Hour)) {
		t.Error("still due though nothing waits any more")
	}
}
