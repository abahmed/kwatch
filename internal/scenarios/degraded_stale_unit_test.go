package scenarios

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
)

func TestWatchGapTellsTheEngineTheWatchWasStale(t *testing.T) {
	t.Parallel()
	base := judgeAt(0)
	var entries []replay.Entry
	for i := range 40 {
		at := base.Add(time.Duration(i) * time.Minute)
		entries = append(entries, noteAt(at, "Failed", "boom"),
			stateAt(at, inventory.Changed, degradedPod, "Running"))
	}
	log := replay.Log{Start: base, Entries: entries}
	e := expectation{Name: "stale-unit"}
	got := watchGapDegradations(degradeInput{log: log, e: e,
		rng: seededRand(e.Name, "watch-gap")})
	if len(got) == 0 {
		t.Fatal("no watch-gap degradation")
	}
	for _, d := range got {
		w := d.opts.Stale
		if w == nil || !w.To.After(w.From) {
			t.Fatalf("%s: stale window %+v", d.label, w)
		}
		if len(w.Kinds) != 1 || w.Kinds[0] != degradedPod.Kind {
			t.Errorf("%s: stale kinds %v, want the informer kind",
				d.label, w.Kinds)
		}
	}
}

func TestOtherFamiliesCarryNoStaleWindow(t *testing.T) {
	t.Parallel()
	log := replay.Log{Start: judgeAt(0), Entries: []replay.Entry{
		noteAt(judgeAt(1), "Failed", "boom")}}
	e := expectation{Name: "stale-unit"}
	for _, d := range degradationsOf(log, e, replay.Result{}) {
		if d.family != "watch-gap" && d.opts.Stale != nil {
			t.Errorf("%s %s carries a stale window", d.family, d.label)
		}
	}
}

func TestStaleDependenciesNilWindowIsFresh(t *testing.T) {
	t.Parallel()
	deps := newDependenciesStale(nil)
	if deps.Incidents == nil || deps.Detectors == nil {
		t.Fatal("dependencies not composed")
	}
}
