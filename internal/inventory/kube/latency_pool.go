package kube

import "time"

// Callers of a Service that has all but stopped wait for their answers,
// so it is asked less often the slower it gets: a round alone then holds
// too few requests to judge. For a Service that was fast before, such
// rounds are counted together until they hold minTimedRequests.
const (
	// pooledShare is how many of the pooled requests must be slow: few
	// requests over several minutes say something only when next to none
	// was fast.
	pooledShare = 0.9
	// pooledWindows is how many pooled windows in a row are sustained,
	// beside the slowRounds they span.
	pooledWindows = 2
)

// latencyPool is what rounds with too few requests counted so far.
type latencyPool struct {
	counts latencyCounts
	from   time.Time
	rounds int
}

// window is what one judgement is made on.
type window struct {
	counts latencyCounts
	from   time.Time
	rounds int
	pooled bool
}

// slowShare is the share of slow requests that makes the window slow.
func (w window) slowShare() float64 {
	if w.pooled {
		return pooledShare
	}
	return slowShare
}

// window returns the round's counts, or those of the rounds pooled with
// it; false while there are too few requests to judge.
func (s *slowness) window(
	c latencyCounts, from, now time.Time,
) (window, bool) {
	if c.total >= minTimedRequests {
		s.pool = latencyPool{}
		return window{counts: c, from: from, rounds: 1}, true
	}
	if s.run == 0 && s.fast < fastRounds {
		return window{}, false
	}
	p := &s.pool
	if p.rounds == 0 || now.Sub(p.from) > latencyHold ||
		c.total > 0 && p.counts.total > 0 && c.bound != p.counts.bound {
		*p = latencyPool{from: from}
	}
	p.counts, p.rounds = p.counts.add(c), p.rounds+1
	if p.counts.total < minTimedRequests {
		return window{}, false
	}
	w := window{counts: p.counts, from: p.from, rounds: p.rounds,
		pooled: true}
	*p = latencyPool{}
	return w, true
}
