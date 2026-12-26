package license

import (
	"context"
	"testing"
	"time"
)

// A wall clock that stepped forward once and was then corrected must not
// keep kwatch stopped until real time catches up: the next lease the server
// signs carries its own time and pulls the guard back.
func TestManagerClockGuardRecoversFromAForwardStep(t *testing.T) {
	h := newHarness(t)
	h.run()
	h.clock.Advance(20 * 24 * time.Hour) // a bogus step forward
	if st := h.m.Status(); st.State.Watching() {
		t.Fatalf("the stepped clock still reads active: %+v", st)
	}
	// NTP corrects it, an hour after the first lease was issued.
	h.clock.Advance(-20*24*time.Hour + time.Hour)
	h.m.cycle(context.Background())
	if st := h.m.Status(); !st.State.Watching() {
		t.Fatalf("kwatch did not recover after the correction: %+v", st)
	}
	if got := h.m.clock.MaxSeen; got.After(h.clock.Now().Add(time.Hour)) {
		t.Fatalf("the guard stayed ahead of the server: %v", got)
	}
}

// Only a lease newer than the cached one may pull the guard back, so a
// replay of an old response cannot undo a rolled-back clock check.
func TestManagerClockGuardIgnoresAReplayedLease(t *testing.T) {
	h := newHarness(t)
	h.run()
	old := h.leases.lease
	h.clock.Advance(8 * 24 * time.Hour) // lease and grace are over
	if st := h.m.Status(); st.State != StateExpired {
		t.Fatalf("expired: %+v", st)
	}
	h.clock.Advance(-7 * 24 * time.Hour) // clock set back into the lease
	h.worker.set(func(p string) (int, map[string]any, map[string]string) {
		if p == "/license/renew" || p == "/license/activate" {
			return 200, map[string]any{"lease": old}, nil
		}
		return 0, nil, nil
	})
	h.m.cycle(context.Background())
	if st := h.m.Status(); st.State.Watching() {
		t.Fatalf("a replayed lease revived it: %+v", st)
	}
}

// A wall clock that jumps while kwatch runs is not time passing: the
// monotonic clock says how long the lease really ran.
func TestManagerWallClockJumpDoesNotEndTheLease(t *testing.T) {
	h := newHarness(t)
	var elapsed time.Duration
	h.m.cfg.Monotonic = func() time.Duration { return elapsed }
	h.run()
	h.worker.srv.Close()
	h.clock.Advance(400 * 24 * time.Hour) // the wall clock only
	elapsed += time.Hour
	if st := h.m.Status(); st.State != StateActive {
		t.Fatalf("a jump forward: %+v", st)
	}
	h.clock.Advance(-800 * 24 * time.Hour)
	if st := h.m.Status(); st.State != StateActive {
		t.Fatalf("a jump back: %+v", st)
	}
	elapsed += 8 * 24 * time.Hour // the lease and its grace really ended
	if st := h.m.Status(); st.State != StateExpired {
		t.Fatalf("after the lease: %+v", st)
	}
}

// A rebuild inside the process makes a new manager. It continues from
// the time the process started, not from a wall clock that jumped since.
func TestManagerRebuildKeepsTheProcessTimeline(t *testing.T) {
	h := newHarness(t)
	h.run()
	start := time.Now()
	m := h.newManager(h.key)
	m.cfg.ClockAnchor = start
	m.cfg.Now = func() time.Time { return start.Add(time.Minute) }
	if got := m.nowLocked(); !got.Equal(start.Add(time.Minute)) {
		t.Fatalf("time = %v, want a minute after the start", got)
	}
}
