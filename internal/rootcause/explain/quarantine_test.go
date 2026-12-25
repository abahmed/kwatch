package explain

import (
	"fmt"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// brokenLinks panics while a named workload is read, as a rule that
// trips over one object would.
type brokenLinks struct{ prefixes []string }

func (b brokenLinks) Links(id inventory.EntityID) []Link {
	for _, prefix := range b.prefixes {
		if strings.HasPrefix(id.Name, prefix) {
			panic("bug on " + id.Name)
		}
	}
	return nil
}

func crashing(f *fixture, names ...string) {
	for _, name := range names {
		for _, pod := range f.workload("shop", name, 2) {
			f.fail(containerOf(pod), detection.ModeCrashLoop, failingH,
				2, "panic: boom")
		}
	}
}

func TestSolveSetsAsideOnlyTheWorkloadThatPanics(t *testing.T) {
	f := newFixture(t)
	names := []string{"bad", "ugly"}
	for i := range 20 {
		names = append(names, fmt.Sprintf("app-%02d", i))
	}
	crashing(f, names...)
	s := f.snapshot()
	s.Links = brokenLinks{prefixes: []string{"bad", "ugly"}}
	contained := 0
	sv := NewSolver()
	sv.Contained = func([]inventory.EntityID, any) { contained++ }

	sv.Solve(s, nil)

	if contained != 2 {
		t.Errorf("contained = %d, want both broken workloads", contained)
	}
	explained, aside := 0, 0
	for _, area := range sv.Areas() {
		for _, id := range area.Failures {
			switch broken := strings.HasPrefix(id.Name, "bad") ||
				strings.HasPrefix(id.Name, "ugly"); {
			case broken && len(area.Causes) == 0:
				aside++
			case !broken && len(area.Causes) > 0:
				explained++
			}
		}
	}
	if explained != 40 || aside != 4 {
		t.Errorf("explained = %d and set aside = %d, want 40 and 4",
			explained, aside)
	}
}

// Without a workload to blame the panic reaches the caller, which counts
// it and keeps the loop running.
func TestSolvePassesOnAPanicNoWorkloadCauses(t *testing.T) {
	f := newFixture(t)
	crashing(f, "api")
	s := f.snapshot()
	s.Model = nil
	defer func() {
		if recover() == nil {
			t.Error("the panic was swallowed")
		}
	}()
	NewSolver().Solve(s, nil)
}
