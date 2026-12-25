package explain

import "time"

// The rules read the clock in a few places: a registry is blamed for
// silent pulls only after PullReasonWait, a node group only once it has
// booted. A cached area is solved again when something it read moves,
// and a deadline that passes moves nothing. So a rule that answers "not
// yet" notes when it would answer otherwise, and the area is stale from
// then on.

// decidesAt notes that a rule may decide differently at the given time.
func (v *view) decidesAt(at time.Time) {
	if !at.After(v.s.Now) {
		return
	}
	if v.revisit.IsZero() || at.Before(v.revisit) {
		v.revisit = at
	}
}

// Due reports whether a cached area waits for a time that has come, so
// a Solve at now would solve it again though nothing moved.
func (sv *Solver) Due(now time.Time) bool {
	for _, a := range sv.areas {
		if a.due(now) {
			return true
		}
	}
	return false
}

func (a solvedArea) due(now time.Time) bool {
	return !a.revisit.IsZero() && !now.Before(a.revisit)
}
