package pipeline

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
)

// firstSolveWait is the longest the first explanation waits for the
// sources: a required kind that never syncs must not keep kwatch quiet.
const firstSolveWait = 30 * time.Second

// firstSolve holds the first explanation of a start until the sources
// are listed and the changes made before kwatch started are read back
// (reconcileDowntime). Explained earlier, a failure opens its incident at
// whatever half of the cluster is listed, and the real cause, known a
// moment later, finds the incident already placed.
type firstSolve struct {
	// until ends the wait; zero when nothing is held.
	until time.Time
	// held are the transitions waiting for the first explanation.
	held []detection.Transition
}

// start begins the wait at now.
func (f *firstSolve) start(now time.Time) {
	f.until = now.Add(firstSolveWait)
}

// end lets the next evaluation explain everything held.
func (f *firstSolve) end() { f.until = time.Time{} }

// waiting reports whether an explanation at now must wait, keeping its
// transitions for the one that runs.
func (f *firstSolve) waiting(
	now time.Time, transitions []detection.Transition,
) bool {
	if f.until.IsZero() || !now.Before(f.until) {
		return false
	}
	f.held = append(f.held, transitions...)
	return true
}

// release returns the held transitions followed by the new ones. What was
// raised and cleared while waiting, as when half of the cluster was listed,
// never was: only its end is told.
func (f *firstSolve) release(
	transitions []detection.Transition,
) []detection.Transition {
	held := f.held
	f.held = nil
	f.end()
	if len(held) == 0 {
		return transitions
	}
	return withoutEnded(append(held, transitions...))
}

// withoutEnded drops the transitions of a finding before its last clear.
func withoutEnded(transitions []detection.Transition) []detection.Transition {
	cleared := map[detection.Key]int{}
	for i, t := range transitions {
		if t.Kind == detection.Cleared {
			cleared[t.Finding.Key()] = i
		}
	}
	out := make([]detection.Transition, 0, len(transitions))
	for i, t := range transitions {
		if end, ok := cleared[t.Finding.Key()]; !ok || i >= end {
			out = append(out, t)
		}
	}
	return out
}
