package scorecard

import (
	"sort"
	"time"
)

// Told is one message that stated a cause for an incident: what people
// were told, and when. A message that states no cause is not one.
type Told struct {
	// Incident is the incident the message was about, with a revised
	// cause counted under the incident that took it over.
	Incident string
	// At is when people heard it; Since is when the incident's failure
	// began, so At-Since is how long they waited.
	At, Since time.Time
	// Cause is the entity the message blamed.
	Cause string
	// Right: the cause is one the label allows as the root. Wrong: it
	// names an entity the label rules out. Neither: a related entity
	// (an owner, or a labelled unrelated incident) that is no verdict.
	Right, Wrong bool
}

// Story is everything one scenario told people about its causes, in the
// order they heard them.
type Story struct {
	Name string
	Told []Told
	// Timed is true when the time to the first correct cause is
	// meaningful: the label names a root and the replay is not a cold
	// start, which measures the sync and not detection.
	Timed bool
}

// Revisions counts the times each incident changed the cause it told,
// one number per incident that told any cause. Going from one blamed
// entity to another is a revision; repeating one is not.
func (s Story) Revisions() []int {
	last := map[string]string{}
	changes := map[string]int{}
	var order []string
	for _, t := range s.Told {
		before, seen := last[t.Incident]
		if !seen {
			order = append(order, t.Incident)
		} else if before != t.Cause {
			changes[t.Incident]++
		}
		last[t.Incident] = t.Cause
	}
	out := make([]int, len(order))
	for i, id := range order {
		out[i] = changes[id]
	}
	return out
}

// MostRevisions is the most cause changes of any one incident.
func (s Story) MostRevisions() int {
	most := 0
	for _, n := range s.Revisions() {
		most = max(most, n)
	}
	return most
}

// WrongEver reports a wrong cause told at any time, not only at the end.
func (s Story) WrongEver() bool {
	for _, t := range s.Told {
		if t.Wrong {
			return true
		}
	}
	return false
}

// firstRight is the earliest message that told a correct cause.
func (s Story) firstRight() (Told, bool) {
	var best Told
	found := false
	for _, t := range s.Told {
		if t.Right && !t.Wrong && (!found || t.At.Before(best.At)) {
			best, found = t, true
		}
	}
	return best, found
}

// TimeToCorrect is the wait from the first failure to the first message
// that told a correct cause; false when none did or the story is not
// timed.
func (s Story) TimeToCorrect() (time.Duration, bool) {
	right, ok := s.firstRight()
	if !ok || !s.Timed {
		return 0, false
	}
	return right.At.Sub(right.Since), true
}

// WrongBeforeCorrect reports a wrong cause told strictly before the
// first correct one.
func (s Story) WrongBeforeCorrect() bool {
	right, ok := s.firstRight()
	if !ok {
		return false
	}
	for _, t := range s.Told {
		if t.Wrong && t.At.Before(right.At) {
			return true
		}
	}
	return false
}

// Stability is the answer stability and honesty of a set of stories.
type Stability struct {
	Stories []Story
	// Incidents is how many incidents told a cause at least once.
	Incidents int
	// MostRevisions and MeanRevisions are the cause changes of one
	// incident: its most, and the mean over the incidents that told one.
	MostRevisions int
	MeanRevisions float64
	// WrongEver counts the stories that told a wrong cause at any time.
	WrongEver int
	// Timed counts the stories with a time to the first correct cause;
	// P50 and P95 are over those.
	Timed    int
	P50, P95 time.Duration
	// Answered counts the stories that told a correct cause at some
	// time; WrongBefore counts those that told a wrong one before it.
	Answered, WrongBefore int
}

// Measure computes the stability of the stories.
func Measure(stories []Story) Stability {
	s := Stability{Stories: stories}
	total := 0
	var delays []time.Duration
	for _, story := range stories {
		for _, n := range story.Revisions() {
			s.Incidents++
			total += n
			s.MostRevisions = max(s.MostRevisions, n)
		}
		if story.WrongEver() {
			s.WrongEver++
		}
		if _, ok := story.firstRight(); ok {
			s.Answered++
			if story.WrongBeforeCorrect() {
				s.WrongBefore++
			}
		}
		if d, ok := story.TimeToCorrect(); ok {
			delays = append(delays, d)
		}
	}
	if s.Incidents > 0 {
		s.MeanRevisions = float64(total) / float64(s.Incidents)
	}
	s.Timed = len(delays)
	s.P50, s.P95 = nearestRank(delays, 50), nearestRank(delays, 95)
	return s
}

// WrongBeforePercent is the share of stories that told a correct cause
// after having told a wrong one.
func (s Stability) WrongBeforePercent() float64 {
	return percent(s.WrongBefore, s.Answered)
}

// nearestRank is the pct-th percentile by nearest rank; zero for none.
func nearestRank(delays []time.Duration, pct int) time.Duration {
	if len(delays) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), delays...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[(len(sorted)*pct+99)/100-1]
}
