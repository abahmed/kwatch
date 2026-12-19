package explain

import (
	"testing"
	"time"
)

// A relist after a stale watch stamps every object it delivers with the
// time of the list, like a first list at start: two failures stamped at
// one resync are not a co-onset.
func TestCoOnsetIgnoresOnsetsStampedAtAResync(t *testing.T) {
	f := newFixture(t)
	pods := twoWorkloadFailures(f, 30, 30)
	s := f.snapshot()
	s.Resynced = []time.Time{t0.Add(30 * time.Minute)}
	if n, _, ok := newView(s).coOnset(pods); ok || n != 0 {
		t.Errorf("onsets stamped at a resync counted: %d, ok %v", n, ok)
	}
}

// A resync elsewhere in time does not hide a live onset.
func TestCoOnsetKeepsOnsetsAwayFromAResync(t *testing.T) {
	f := newFixture(t)
	pods := twoWorkloadFailures(f, 30, 30)
	s := f.snapshot()
	s.Resynced = []time.Time{t0.Add(10 * time.Minute)}
	if _, _, ok := newView(s).coOnset(pods); !ok {
		t.Error("an onset away from the resync was dropped")
	}
}

func TestObservedAtStartCoversTheStartAndEveryResync(t *testing.T) {
	f := newFixture(t)
	s := f.snapshot()
	s.Started = t0.Add(5 * time.Minute)
	s.Resynced = []time.Time{t0.Add(20 * time.Minute),
		t0.Add(40 * time.Minute)}
	v := newView(s)
	for _, at := range []time.Duration{5, 20, 40} {
		if !v.observedAtStart(t0.Add(at * time.Minute)) {
			t.Errorf("+%dm not read as stamped at start or resync", at)
		}
	}
	if v.observedAtStart(t0.Add(30 * time.Minute)) {
		t.Error("a time between the resyncs read as stamped")
	}
}
