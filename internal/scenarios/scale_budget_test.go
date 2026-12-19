package scenarios

import (
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// scaleBudget is what a profile may cost. Every number is the value
// measured on the reference run (see the log of TestScaleBudget) with
// headroom: 15% on the deterministic ones (heap, model, file size), more
// on CPU time, which a busy CI runner makes noisy. Raise a budget only
// with the reason in the commit: a budget that grows by habit is no
// budget.
type scaleBudget struct {
	// heapMiB bounds the live heap after a collection, the model and the
	// engine's own state, without the generated log.
	heapMiB float64
	// allocs and bytes bound what one observation of the busy period
	// costs the engine, the flight recorder and the stores together.
	allocs, bytes float64
	// p50 and p99 bound the CPU time of one look; busy bounds the CPU
	// time per simulated second while the cluster churns, as a share
	// of one core.
	p50, p99 time.Duration
	busy     float64
	// fileMiB bounds the state file after the churn and one compaction
	// pass; commit bounds the CPU time of the 99th percentile flight
	// batch, and rewrite the wall time of the copy a start makes of an
	// oversized file (shrink.go), which holds every write meanwhile.
	fileMiB float64
	commit  time.Duration
	rewrite time.Duration
	// tombstones bounds the records of deleted objects the model keeps.
	tombstones int
	// strays bounds the incidents the background churn raises alone.
	strays int
}

// scaleBudgets are the budgets by profile name. The short profile is
// enforced in CI (make verify-latency). The large one has none: it is
// measured by hand, and its numbers are in docs/production-goals.md.
var scaleBudgets = map[string]scaleBudget{
	"short": {
		heapMiB: 210, allocs: 240, bytes: 75000,
		p50: 100 * time.Millisecond, p99: 1200 * time.Millisecond,
		busy: 0.02, fileMiB: 60, commit: 400 * time.Millisecond,
		rewrite:    10 * time.Second,
		tombstones: 6000, strays: 0,
	},
}

// scaleHoursEnv lengthens the churn to this many simulated hours, for
// the growth of the state file over a day (make scale-state).
const scaleHoursEnv = "KWATCH_SCALE_HOURS"

func scaleProfileForRun(t testing.TB) scaleProfile {
	p := activeScaleProfile()
	if hours := os.Getenv(scaleHoursEnv); hours != "" {
		n, err := strconv.Atoi(hours)
		if err != nil || n < 1 {
			t.Fatalf("%s=%q: want whole hours", scaleHoursEnv, hours)
		}
		p.churn = time.Duration(n) * time.Hour
	}
	return p
}

// customAuthoredAllowance is room for the tombstones of kinds that do not
// churn, which the cap does not bound and which the profile has few of.
const customAuthoredAllowance = 500

func TestScaleBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a large cluster")
	}
	if raceEnabled {
		t.Skip("CPU and heap are measured without -race: " +
			"make verify-latency")
	}
	p := scaleProfileForRun(t)
	m, state := runScaleState(t, p)
	r := state.settle()
	m.report(t)
	state.report(t, r)
	if missing := missingPlants(m.gen.plants, m.incidents); len(missing) > 0 {
		t.Fatalf("planted failures with no incident: %v (incidents: %v)",
			missing, rootsOf(m.incidents))
	}
	// Whatever the length of the churn, the tombstones of replaced pods
	// stay under their cap (the model prunes as the application does).
	if got := m.model.PodTombstones; got > inventory.MaxPodTombstones {
		t.Errorf("%d pod and container tombstones, over the cap of %d",
			got, inventory.MaxPodTombstones)
	}
	// The same for the custom resources an operator makes in bulk.
	if got := m.model.CustomTombstones; got > inventory.MaxChurnTombstones+
		customAuthoredAllowance {
		t.Errorf("%d custom tombstones, over the cap of %d", got,
			inventory.MaxChurnTombstones)
	}
	if b, ok := scaleBudgets[p.name]; ok && p.churn == scaleShort.churn {
		b.check(t, m, state, r)
	}
}

// check fails the test for every number over its budget.
func (b scaleBudget) check(
	t testing.TB, m *scaleMeasure, s *scaleState, r scaleStateResult,
) {
	t.Helper()
	over := func(name string, got, limit float64, unit string) {
		if got > limit {
			t.Errorf("%s is %.1f%s, over its budget of %.1f%s", name, got,
				unit, limit, unit)
		}
	}
	over("live heap", m.heapMiB, b.heapMiB, " MiB")
	over("allocations per observation", m.mallocs, b.allocs, "")
	over("bytes allocated per observation", m.bytes, b.bytes, "")
	over("look CPU p50", inMs(percentile(m.churnLooks, 0.5)), inMs(b.p50),
		" ms")
	over("look CPU p99", inMs(percentile(m.churnLooks, 0.99)), inMs(b.p99),
		" ms")
	over("CPU share while busy", m.busyCPU(), b.busy, "")
	over("state file", r.fileMiB, b.fileMiB, " MiB")
	over("flight batch CPU p99", inMs(percentile(s.flushes, 0.99)),
		inMs(b.commit), " ms")
	over("state file rewrite", inMs(r.copyTime), inMs(b.rewrite), " ms")
	over("tombstones", float64(m.model.Tombstones), float64(b.tombstones),
		"")
	over("stray incidents",
		float64(len(strayRoots(m.gen.plants, m.incidents))),
		float64(b.strays), "")
	if m.model.Entities < m.profile.pods() {
		t.Errorf("the model holds %d entities for %d pods",
			m.model.Entities, m.profile.pods())
	}
}

func inMs(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}
