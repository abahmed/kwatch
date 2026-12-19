package replay

import (
	"sync"
	"time"
)

// timerRequest is one engine wait: the deadline it asked for and the
// channel that wakes it.
type timerRequest struct {
	at   time.Time
	fire chan time.Time
}

// simClock is a pipeline.Clock whose time moves only when the driver sets
// it. After hands each wait to the driver, which is how the driver knows
// the engine has finished an iteration and is idle.
type simClock struct {
	mu       sync.Mutex
	now      time.Time
	requests chan timerRequest
	stopped  chan struct{}
	// workers are the pending worker timers, fired as time reaches them.
	workers []timerRequest
	// over is set once the replay stopped; see Timer.
	over bool
}

func newSimClock(start time.Time) *simClock {
	return &simClock{
		now: start, requests: make(chan timerRequest),
		stopped: make(chan struct{}),
	}
}

func (c *simClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *simClock) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if at.After(c.now) {
		c.now = at
	}
	c.fireDueLocked()
}

// Timer is the worker timer of a replay. It fires when the simulated
// time reaches the deadline, so storage batches are cut at the same
// simulated moments on every run. Once the replay is over, simulated
// time no longer moves: the waits still pending fire at once, and later
// timers, which are only the shutdown deadlines of the workers, fall
// back to real time as a safety net that a healthy replay never reaches.
func (c *simClock) Timer(wait time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.over {
		return time.After(wait)
	}
	request := timerRequest{
		at: c.now.Add(max(wait, 0)), fire: make(chan time.Time, 1),
	}
	c.workers = append(c.workers, request)
	c.fireDueLocked()
	return request.fire
}

// finish marks the replay as over and fires every pending worker timer.
func (c *simClock) finish() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.over = true
	c.fireDueLocked()
}

func (c *simClock) fireDueLocked() {
	var kept []timerRequest
	for _, w := range c.workers {
		if c.over || !w.at.After(c.now) {
			w.fire <- w.at
			continue
		}
		kept = append(kept, w)
	}
	c.workers = kept
}

func (c *simClock) After(wait time.Duration) <-chan time.Time {
	request := timerRequest{
		at: c.Now().Add(max(wait, 0)), fire: make(chan time.Time, 1),
	}
	select {
	case c.requests <- request:
	case <-c.stopped:
	}
	return request.fire
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
