package incident

// sentMark remembers how much of an incident's timeline the last
// delivered message covered. It counts entries instead of comparing
// times: several entries noted in one evaluation share a timestamp, and
// a time mark would either repeat or skip them.
//
// The mark moves only for messages people actually got. A decision that
// is dropped as out of scope, or held back (for an investigation or the
// startup summary), leaves the mark where it was; the hold's release
// moves it.
type sentMark struct {
	// noted counts the entries of the timeline as they were noted: one
	// more for each entry added, one less for each removed (see
	// removed), which moves the marks with it. reported still allows
	// for entries trimmed from the front, which none are now.
	noted int
	// covered is the noted count the last delivered message covered,
	// or unknownMark.
	covered int
	// pending is the noted count of the latest decision, which waits
	// for its delivery to be confirmed or held.
	pending int
	// before is covered from before the latest decision, restored when
	// that decision turns out not to be delivered.
	before int
	// told is true once a message of this incident reached people: the
	// announcement was delivered, not just decided. A held or out-of-scope
	// announcement leaves it false, so an incident nobody heard of never
	// reads as "failing again". toldBefore restores it with before.
	told, toldBefore bool
	// carried is true while covered is the mark a restored record
	// saved, before any message of this run moved it (restoredSent);
	// carriedBefore restores it with before.
	carried, carriedBefore bool
}

// spokeThisRun reports whether a message of this run covered the
// incident's timeline: false for a restored incident until then.
func (s sentMark) spokeThisRun() bool {
	return s.covered != unknownMark && !s.carried
}

// unknownMark is covered when no one knows what was delivered: after a
// restart the mark is not persisted.
const unknownMark = -1

// restoredMark is the mark of an incident restored with n timeline
// entries: what was delivered before the restart is unknown, but whether
// anyone was told at all is kept.
func restoredMark(n int, told bool) sentMark {
	return sentMark{noted: n, covered: unknownMark,
		pending: unknownMark, before: unknownMark,
		told: told, toldBefore: told}
}

// reported converts the mark into a count of the first entries of a
// timeline of length n. known is false when the mark is unknown.
func (s sentMark) reported(n int) (count int, known bool) {
	if s.covered == unknownMark {
		return 0, false
	}
	trimmed := s.noted - n
	return min(max(s.covered-trimmed, 0), n), true
}

// removed records that the k-th noted entry (1-based) left the
// timeline. Every mark at or past it covered it, so it moves down by
// one; a mark before it stays. An entry no delivered message covered is
// removed without moving the delivered mark, so the next update still
// starts right after the last line people got.
func (s *sentMark) removed(k int) {
	s.noted--
	for _, mark := range []*int{&s.covered, &s.pending, &s.before} {
		if *mark != unknownMark && *mark >= k {
			*mark--
		}
	}
}

// decided records a new decision. delivered is false when the decision
// is known not to reach anyone yet: its incident is out of scope or its
// announcement is held.
func (s *sentMark) decided(delivered bool) {
	s.before, s.pending = s.covered, s.noted
	s.toldBefore, s.carriedBefore = s.told, s.carried
	if delivered {
		s.covered, s.told, s.carried = s.noted, true, false
	}
}

// confirm marks the latest decision as delivered.
func (s *sentMark) confirm() {
	s.covered, s.told, s.carried = s.pending, true, false
}

// withdraw marks the latest decision as not delivered.
func (s *sentMark) withdraw() {
	s.covered, s.told = s.before, s.toldBefore
	s.carried = s.carriedBefore
}
