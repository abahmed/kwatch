package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// twoWorkloadFailures fails one pod of each of two workloads at the
// given minutes after t0 and returns the two pods.
func twoWorkloadFailures(
	f *fixture, a, b int,
) []inventory.EntityID {
	one := f.workload("shop", "api", 1)[0]
	two := f.workload("shop", "cart", 1)[0]
	f.fail(one, "NotReady", failingH, a, "")
	f.fail(two, "NotReady", failingH, b, "")
	return []inventory.EntityID{one, two}
}

// A first list gives every failure the moment kwatch started, which
// says when kwatch noticed, not that the workloads began together.
func TestCoOnsetIgnoresOnsetsStampedAtStart(t *testing.T) {
	f := newFixture(t)
	pods := twoWorkloadFailures(f, 30, 30)
	s := f.snapshot()
	if _, _, ok := newView(s).coOnset(pods); !ok {
		t.Fatal("control: two live failures at one moment are a co-onset")
	}
	s.Started = t0.Add(30 * time.Minute)
	if n, _, ok := newView(s).coOnset(pods); ok || n != 0 {
		t.Errorf("onsets stamped at start counted: %d workloads, ok %v",
			n, ok)
	}
}

// A failure dated before the start is real: it still counts.
func TestCoOnsetKeepsOnsetsDatedBeforeStart(t *testing.T) {
	f := newFixture(t)
	pods := twoWorkloadFailures(f, 3, 3)
	s := f.snapshot()
	s.Started = t0.Add(30 * time.Minute)
	if _, _, ok := newView(s).coOnset(pods); !ok {
		t.Error("onsets that predate the start were dropped")
	}
}
