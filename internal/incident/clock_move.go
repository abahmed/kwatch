package incident

import "time"

// A schedule kept in local time (a nightly scale-down at 20:00, a job
// that fails at the same time every evening) moves by an hour in UTC
// when daylight saving time begins or ends. kwatch compares times of
// day in UTC and does not know the schedule's zone, so it allows that
// one move: walking back from the newest day, the days before the move
// match at the usual time and the days past it an hour off, all the
// same way. The tolerance stays the same, and a day an hour off
// between days on time is no move: what counts is the better of the
// three ways (no move, an hour later, an hour earlier).

// clockMove is how far daylight saving time moves a local schedule.
const clockMove = time.Hour

// dayMatch reports whether day i, counted back from the newest,
// matches when its times are taken move later.
type dayMatch func(i int, move time.Duration) bool

// movedDays counts the days of n, nearest first, that match, with no
// move or with one move of clockMove either way (daysWith), and keeps
// the best. It counts at most limit days and returns the index of the
// oldest day counted, or -1 when none is.
func movedDays(n, limit int, match dayMatch) (count, oldest int) {
	count, oldest = 0, -1
	for _, move := range []time.Duration{0, clockMove, -clockMove} {
		if c, o := daysWith(n, limit, match, move); c > count {
			count, oldest = c, o
		}
	}
	return count, oldest
}

// daysWith counts the days of n, nearest first, that match at no move
// until one matches only at move, and at move from that one on.
func daysWith(
	n, limit int, match dayMatch, move time.Duration,
) (count, oldest int) {
	shift := time.Duration(0)
	oldest = -1
	for i := 0; i < n && count < limit; i++ {
		switch {
		case match(i, shift):
		case shift == 0 && move != 0 && match(i, move):
			shift = move
		default:
			continue
		}
		count, oldest = count+1, i
	}
	return count, oldest
}
