package alertmanager

import (
	"sync"
	"time"
)

// Failed authentication: 10 per minute per address, then 429.
const (
	maxAuthFailures = 10
	failureWindow   = time.Minute
	maxTracked      = 1024
)

// limiter holds a token bucket per source address and a count of failed
// authentications. The clock is injected.
type limiter struct {
	mu       sync.Mutex
	now      func() time.Time
	perMin   int
	buckets  map[string]*bucket
	failures map[string][]time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newLimiter(now func() time.Time, perMinute int) *limiter {
	return &limiter{now: now, perMin: perMinute,
		buckets:  map[string]*bucket{},
		failures: map[string][]time.Time{}}
}

// allow takes a token for addr. When none is left it returns how long
// until one is.
func (l *limiter) allow(addr string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.prune(now)
	b, ok := l.buckets[addr]
	if !ok {
		b = &bucket{tokens: float64(l.perMin), last: now}
		l.buckets[addr] = b
	}
	rate := float64(l.perMin) / 60 // tokens per second
	b.tokens = min(float64(l.perMin),
		b.tokens+now.Sub(b.last).Seconds()*rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / rate * float64(time.Second))
	return false, max(wait, time.Second)
}

// blocked reports that addr failed authentication too often.
func (l *limiter) blocked(addr string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	times := recent(l.failures[addr], now)
	l.failures[addr] = times
	if len(times) < maxAuthFailures {
		return false, 0
	}
	return true, max(times[0].Add(failureWindow).Sub(now), time.Second)
}

// fail records a failed authentication.
func (l *limiter) fail(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.failures[addr] = append(recent(l.failures[addr], now), now)
}

func recent(times []time.Time, now time.Time) []time.Time {
	i := 0
	for i < len(times) && now.Sub(times[i]) >= failureWindow {
		i++
	}
	return times[i:]
}

// prune bounds the tables: idle buckets and old failures go.
func (l *limiter) prune(now time.Time) {
	if len(l.buckets) < maxTracked && len(l.failures) < maxTracked {
		return
	}
	for k, b := range l.buckets {
		if now.Sub(b.last) > 10*time.Minute {
			delete(l.buckets, k)
		}
	}
	for k, t := range l.failures {
		if len(recent(t, now)) == 0 {
			delete(l.failures, k)
		}
	}
}
