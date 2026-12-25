package kube

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// How slow requests to a Service are, on the Service. The attributes are
// there only while most requests have stayed slow.
const (
	// AttrLatencyRequests and AttrLatencySlow are the requests last
	// judged (see window) and those of them over the bound.
	AttrLatencyRequests = "latency.requests"
	AttrLatencySlow     = "latency.slow"
	// AttrLatencyBound is the duration, in seconds, the slow ones took
	// longer than.
	AttrLatencyBound = "latency.bound.seconds"
	// AttrLatencySlowSince is when most requests began to be slow.
	AttrLatencySlowSince = "latency.slow.since"
	// AttrLatencyBefore lists the facts of SlowCauses that already
	// held while the requests were fast, one a line.
	AttrLatencyBefore = "latency.before"
	// AttrLatencySource is "gateway" or "application".
	AttrLatencySource = "latency.source"
)

const (
	latencySource = "request-durations"
	// minTimedRequests is the fewest requests a judgement is made on: a
	// quiet night is no reading, never a fault.
	minTimedRequests = 20
	// slowShare of a round's requests over the bound is slow; under
	// recoveredShare it has ended.
	slowShare      = 0.5
	recoveredShare = 0.25
	// slowRounds in a row are sustained; fastRounds before them make
	// it a change: a Service that is always slow is never told.
	slowRounds  = 5
	fastRounds  = 5
	latencyHold = 10 * time.Minute
)

// slowness is the history of one Service's request durations.
type slowness struct {
	fast, run          int
	known              bool
	start, since, last time.Time
	// before and earlier are the facts beside the Service in the last
	// fast round and in the one before it. The earlier is the one kept
	// once it slows down: what slows it may show in a reading a round
	// before the requests do.
	before, earlier string
	// pool holds the rounds with too few requests, windows how many
	// judgements in a row were slow, and judged what the latest one
	// was made on.
	pool    latencyPool
	windows int
	judged  latencyCounts
}

// observe adds one round's counts; from is the previous round. It
// reports whether the Service has anything to tell.
func (s *slowness) observe(
	c latencyCounts, facts func() string, from, now time.Time,
) bool {
	told := !s.since.IsZero()
	s.judged = latencyCounts{}
	w, ok := s.window(c, from, now)
	if !ok {
		if told && now.Sub(s.last) > latencyHold {
			*s = slowness{}
			return true
		}
		return false
	}
	s.last, s.judged = now, w.counts
	switch share := w.counts.slow() / w.counts.total; {
	case share >= w.slowShare():
		s.slowWindow(w)
	case share < recoveredShare:
		fast := s.fast
		if s.run > 0 {
			fast = 0
		}
		*s = slowness{fast: min(fast+1, fastRounds), last: now,
			before: facts(), earlier: s.before}
		return told
	case !told:
		s.run, s.windows = 0, 0
	}
	return !s.since.IsZero()
}

func (s *slowness) slowWindow(w window) {
	if s.run == 0 {
		s.known, s.start, s.fast = s.fast >= fastRounds, w.from, 0
	}
	s.run += w.rounds
	s.windows++
	if s.known && s.run >= slowRounds && s.windows >= pooledWindows {
		s.since = s.start
	}
}

// observation describes the slowness of a Service; an ended one carries
// no attribute.
func (s *slowness) observation(
	service inventory.EntityID, source string, now time.Time,
) inventory.Observation {
	attrs := map[string]inventory.Value{}
	if !s.since.IsZero() {
		attrs[AttrLatencySlowSince] = inventory.Time(s.since)
		attrs[AttrLatencySource] = inventory.Text(source)
		attrs[AttrLatencyBefore] = inventory.Text(s.earlier)
		if c := s.judged; c.total > 0 {
			attrs[AttrLatencyRequests] = inventory.Number(c.total)
			attrs[AttrLatencySlow] = inventory.Number(c.slow())
			attrs[AttrLatencyBound] = inventory.Number(c.bound)
		}
	}
	return inventory.Observation{Kind: inventory.Observed,
		Source: latencySource, At: now, Entity: service,
		Attributes: attrs}
}
