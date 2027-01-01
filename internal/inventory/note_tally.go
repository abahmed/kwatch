package inventory

import "time"

// Sighting is the count a report had when it was seen. A report's count
// grows by one per occurrence, and At is when the latest one happened.
type Sighting struct {
	At    time.Time
	Count int
}

// The steps of a report are the sightings a count inside a window starts
// from: one per minute for the last stepFineSpan before its latest
// sighting, one per quarter hour before that, none older than stepSpan.
const (
	stepFineSpan = 16 * time.Minute
	stepCoarse   = 15 * time.Minute
	stepSpan     = 75 * time.Minute
)

// newOccurrence is a report first seen as s.
func newOccurrence(s Sighting) Occurrence {
	return Occurrence{At: s.At, Count: s.Count, First: s}
}

// seenAgain returns o seen again as s, counting up. The latest sighting
// it replaces becomes a step, in a new slice: readers hold the old one.
func (o Occurrence) seenAgain(s Sighting) Occurrence {
	steps := o.Steps[:len(o.Steps):len(o.Steps)]
	if !o.At.Equal(o.First.At) || o.Count != o.First.Count {
		steps = append(steps, Sighting{o.At, o.Count})
	}
	o.Steps = thinSteps(steps, s.At)
	o.At, o.Count = s.At, s.Count
	return o
}

// thinSteps keeps the first step of each slot (stepSlot) seen from
// latest, dropping those older than stepSpan.
func thinSteps(steps []Sighting, latest time.Time) []Sighting {
	out := make([]Sighting, 0, len(steps))
	for _, step := range steps {
		if latest.Sub(step.At) >= stepSpan {
			continue
		}
		if n := len(out); n > 0 &&
			stepSlot(out[n-1].At, latest).Equal(stepSlot(step.At, latest)) {
			continue
		}
		out = append(out, step)
	}
	return out
}

// stepSlot is the minute of a recent step and the quarter hour of an
// older one.
func stepSlot(at, latest time.Time) time.Time {
	if latest.Sub(at) < stepFineSpan {
		return at.Truncate(time.Minute)
	}
	return at.Truncate(stepCoarse)
}

// Tally is what a note's reports say about a window of time.
type Tally struct {
	// Count is how many occurrences are known to fall inside the window.
	Count int
	// First and Last are when the first and the last of them happened.
	First, Last time.Time
	// Earlier is set when some of them came with a report first seen
	// inside the window with a count above one: those happened before
	// First, at a time not known.
	Earlier bool
}

// Add returns the tally of both.
func (t Tally) Add(o Tally) Tally {
	if o.Count == 0 {
		return t
	}
	if t.Count == 0 {
		return o
	}
	t.Count += o.Count
	if o.First.Before(t.First) {
		t.First = o.First
	}
	if o.Last.After(t.Last) {
		t.Last = o.Last
	}
	t.Earlier = t.Earlier || o.Earlier
	return t
}

// TallySince adds up the occurrences of the note's reports at or after
// since. A report seen before since counts from its first sighting
// inside the window, so an Event that counted up for hours adds only
// what it added there, not its whole count.
func (n Note) TallySince(since time.Time) Tally {
	var out Tally
	for _, o := range n.Recent {
		out = out.Add(o.tallySince(since))
	}
	return out
}

// CountSince is how many occurrences TallySince counts.
func (n Note) CountSince(since time.Time) int {
	return n.TallySince(since).Count
}

func (o Occurrence) tallySince(since time.Time) Tally {
	if o.At.Before(since) {
		return Tally{}
	}
	if !o.First.At.Before(since) {
		return Tally{Count: max(o.Count, 1), First: o.First.At, Last: o.At,
			Earlier: o.First.Count > 1}
	}
	base := Sighting{o.At, o.Count}
	for _, step := range o.Steps {
		if !step.At.Before(since) {
			base = step
			break
		}
	}
	return Tally{Count: max(o.Count-base.Count, 0) + 1, First: base.At,
		Last: o.At}
}
