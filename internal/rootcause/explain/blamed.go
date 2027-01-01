package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// BlamedChanges returns the changes of c that can have caused its
// failures, oldest first. A change made after the first failure began
// cannot have caused it (but see blamedInSlack), and a scale-only change
// is usually a reaction: an autoscaler adding replicas after a bad
// rollout. Scale changes are kept only when nothing else changed before
// the failure, because a scale-up can be the cause (no room for the new
// replicas). Setting the root to zero replicas is no such reaction: it
// takes every pod away.
func (s Snapshot) BlamedChanges(c Cause) []inventory.Change {
	onset := s.blameOnset(c)
	var before, scales []inventory.Change
	for _, change := range c.Changes {
		if !onset.IsZero() && change.At.After(onset) &&
			!blamedInSlack(c, change, onset) {
			continue
		}
		if change.Classify() == inventory.ClassScale &&
			(change.Entity != c.Root || !change.ToZero()) {
			scales = append(scales, change)
			continue
		}
		before = append(before, change)
	}
	if len(before) == 0 {
		return scales
	}
	return before
}

// blamedInSlack reports a change made after the onset that c is blamed
// for all the same: the solver counts a change made up to TemporalSlack
// after a failure began as its possible cause, since the clocks that
// date the two can differ (changeCutoff), and c's own mode names that
// kind of change. Any other change made after the failure began, such as
// a scale-up or a taint, followed it.
func blamedInSlack(
	c Cause, change inventory.Change, onset time.Time,
) bool {
	if change.At.After(onset.Add(TemporalSlack)) ||
		!c.Mode.Within(ModeChanged) {
		return false
	}
	mode := changeMode(change)
	return mode.Within(c.Mode) ||
		c.Mode == ModeLoadedByRestart && mode != ModeScaled
}

// blameOnset is when the failure of c began.
//
// The failure starts with the root's own findings when it has any (a
// node under memory pressure), otherwise with the first failure it
// explains (the crashing pods of a rollout). Covered failures that
// began earlier for another reason must not hide the root's change.
//
// Of the root's findings, those that began after its last healthy mark
// count: an older one belongs to an earlier episode. When even those
// predate every change of c, the root was already unhealthy before
// anything changed (a Deployment degraded for days), and that old state
// says nothing about a recent rollout; the covered failures' onset is
// used instead.
func (s Snapshot) blameOnset(c Cause) time.Time {
	root := []inventory.EntityID{c.Root}
	onset := s.onset(root, s.lastHealthy(c.Root))
	if onset.IsZero() {
		onset = s.onset(root, time.Time{})
	}
	if !onset.IsZero() && !predatesAll(onset, c.Changes) {
		return onset
	}
	if covered := s.onset(c.Covers, time.Time{}); !covered.IsZero() {
		return covered
	}
	return onset
}

// healthMarks is the part of the model that keeps health marks. A
// Model reader without them, as in some fixtures, has no healthy mark.
type healthMarks interface {
	HealthMarks(id inventory.EntityID, since time.Time) []inventory.HealthMark
}

// lastHealthy is the time of id's latest healthy mark, or zero.
func (s Snapshot) lastHealthy(id inventory.EntityID) time.Time {
	marks, ok := s.Model.(healthMarks)
	if !ok {
		return time.Time{}
	}
	var last time.Time
	for _, mark := range marks.HealthMarks(id, time.Time{}) {
		if !mark.Failing && mark.At.After(last) {
			last = mark.At
		}
	}
	return last
}

// predatesAll reports whether at is before every change.
func predatesAll(at time.Time, changes []inventory.Change) bool {
	for _, change := range changes {
		if !at.Before(change.At) {
			return false
		}
	}
	return true
}

// onset is when the earliest unhealthy finding of the covered failures
// that began at or after since began, or zero when none is known. A
// release compared with the one before it is dated at the release, not at
// the first failure, so it says nothing here.
func (s Snapshot) onset(
	covers []inventory.EntityID, since time.Time,
) time.Time {
	var first time.Time
	for _, id := range covers {
		for _, f := range s.Findings[id] {
			if !unhealthy(f) || f.Since.IsZero() ||
				f.Since.Before(since) ||
				f.Mode == detection.ModeReleaseRegression {
				continue
			}
			if first.IsZero() || f.Since.Before(first) {
				first = f.Since
			}
		}
	}
	return first
}
