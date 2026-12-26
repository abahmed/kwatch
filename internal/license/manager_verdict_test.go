package license

import (
	"context"
	"testing"
	"time"
)

// A refusal before kwatch ever ran with the license gives no notice.
func TestManagerRefusedAtTheFirstStart(t *testing.T) {
	for _, verdict := range refusalVerdicts {
		t.Run(string(verdict), func(t *testing.T) {
			h := newHarness(t)
			h.refuse(verdict)
			if d := h.run(); d != 5*time.Minute {
				t.Fatalf("delay = %v", d)
			}
			st := h.m.Status()
			if st.State != StateRefused || st.Verdict != verdict {
				t.Fatalf("status = %+v", st)
			}
			h.worker.set(nil) // registered again
			h.m.cycle(context.Background())
			if st := h.m.Status(); st.State != StateActive {
				t.Fatalf("after recovery: %+v", st)
			}
			if h.leases.refusal != (RefusalRecord{}) {
				t.Fatal("the refusal was not cleared")
			}
		})
	}
}

// Every answer except a verified refusal is no answer: a running kwatch
// stays active for the whole lease, and a new one keeps waiting.
func TestManagerUnverifiedAnswersChangeNothing(t *testing.T) {
	v, priv := testEnv()
	_ = v
	foreign := SignRefusal(Refusal{KID: "v1", LID: "lic_abcdef1234",
		ClusterUUID: "uuid-1", Nonce: "old", Verdict: VerdictRevoked}, priv)
	answers := map[string]struct {
		status int
		body   map[string]any
	}{
		"unsigned revoked": {403, map[string]any{"error": "revoked",
			"unsigned": true}},
		"replayed refusal": {403, map[string]any{"error": "revoked",
			"unsigned": true, "verdict": foreign}},
		"suspended without a verdict": {403,
			map[string]any{"error": "suspended"}},
		"superseded":     {409, map[string]any{"error": "instance_superseded"}},
		"proof mismatch": {403, map[string]any{"error": "cluster_proof_mismatch"}},
		"proxy page":     {200, map[string]any{"html": "login"}},
		"not found":      {404, map[string]any{}},
		"down":           {503, map[string]any{}},
		"rate limited":   {429, map[string]any{"error": "rate_limited"}},
	}
	for name, a := range answers {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			answer := func(string) (int, map[string]any, map[string]string) {
				body := map[string]any{}
				for k, v := range a.body {
					body[k] = v
				}
				return a.status, body, nil
			}
			h.worker.set(answer)
			h.run()
			if st := h.m.Status(); st.State != StatePending {
				t.Fatalf("before activation: %+v", st)
			}
			h.worker.set(nil)
			h.m.cycle(context.Background())
			h.worker.set(answer)
			h.clock.Advance(48 * time.Hour)
			h.m.cycle(context.Background())
			if st := h.m.Status(); st.State != StateActive {
				t.Fatalf("while running: %+v", st)
			}
			if n := h.worker.count("/license/activate"); n > 2 {
				t.Fatalf("activations = %d: took the binding back", n)
			}
		})
	}
}

// refuse makes every answer a signed refusal.
func (h *harness) refuse(verdict Verdict) {
	h.worker.set(func(string) (int, map[string]any, map[string]string) {
		return 403, map[string]any{"error": string(verdict)}, nil
	})
}

// A verified refusal gives a running kwatch 7 days, counted once: neither
// a restart, a lost lease renewal, another verdict nor a clock set back
// moves the deadline.
func TestManagerRefusalNoticeSurvivesRestarts(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.run()
	h.clock.Advance(25 * time.Hour)
	h.refuse(VerdictReleased)
	h.m.cycle(ctx)
	deadline := h.clock.Now().Add(RefusalNotice)
	check := func(when string, want State, verdict Verdict) {
		t.Helper()
		st := h.m.Status()
		if st.State != want || !st.StopsAt.Equal(deadline) ||
			st.Verdict != verdict {
			t.Fatalf("%s: %+v", when, st)
		}
	}
	check("refused", StateEnding, VerdictReleased)
	h.clock.Advance(3 * 24 * time.Hour)
	h.m = h.newManager(h.key)
	h.refuse(VerdictRevoked)
	h.run()
	check("restarted, another verdict", StateEnding, VerdictRevoked)
	h.clock.Advance(4*24*time.Hour - time.Minute)
	check("last minute, after the lease and its grace", StateEnding,
		VerdictRevoked)
	h.clock.Advance(time.Minute)
	check("over", StateRefused, VerdictRevoked)
	h.clock.Advance(clockPersistEvery) // the guard is written hourly
	check("an hour later", StateRefused, VerdictRevoked)
	h.clock.Advance(-3 * 24 * time.Hour)
	h.m = h.newManager(h.key)
	h.run()
	check("clock set back", StateRefused, VerdictRevoked)
}

// A refusal is about one key: a new key for the same license is asked
// for at once and is not held to the old answer.
func TestManagerRefusalOfAnOldKeyDoesNotStopANewOne(t *testing.T) {
	h := newHarness(t)
	h.run()
	h.refuse(VerdictKeyReplaced)
	h.m.cycle(context.Background())
	h.clock.Advance(RefusalNotice)
	if st := h.m.Status(); st.State != StateRefused {
		t.Fatalf("status = %+v", st)
	}
	h.worker.set(nil)
	_, priv := testEnv()
	k := testKey(testNow.Add(400 * 24 * time.Hour))
	h.m = h.newManager(SignKey(k, priv))
	ctx := context.Background()
	h.m.init(ctx)
	if d := h.m.initialDelay(ctx); d != 0 {
		t.Fatalf("the new key waits %v", d)
	}
	h.m.cycle(ctx)
	if st := h.m.Status(); st.State != StateActive {
		t.Fatalf("status = %+v", st)
	}
}

func TestManagerOfflineGraceExpiry(t *testing.T) {
	h := newHarness(t)
	h.run()
	h.worker.srv.Close() // now unreachable

	m := h.newManager(h.key) // restart with the cached lease
	h.m = m
	m.init(context.Background())
	if st := m.Status(); st.State != StateActive {
		t.Fatalf("cached: %+v", st)
	}
	want := []time.Duration{
		time.Minute, 5 * time.Minute, 15 * time.Minute,
		30 * time.Minute, time.Hour, time.Hour,
	}
	for i, w := range want {
		if d := m.cycle(context.Background()); d != w {
			t.Fatalf("backoff[%d] = %v, want %v", i, d, w)
		}
	}
	if st := m.Status(); st.State != StateActive {
		t.Fatalf("after failures: %+v", st)
	}
	h.clock.Advance(5 * 24 * time.Hour)
	if st := m.Status(); st.State != StateGrace || !st.State.Watching() {
		t.Fatalf("grace: %+v", st)
	}
	h.clock.Advance(3 * 24 * time.Hour)
	if st := m.Status(); st.State != StateExpired {
		t.Fatalf("expired: %+v", st)
	}
}

func TestManagerRenewSigned(t *testing.T) {
	h := newHarness(t)
	h.run()
	first := h.leases.lease
	h.clock.Advance(25 * time.Hour)
	h.m.cycle(context.Background())
	w := h.worker
	if w.count("/license/renew") != 1 || w.badSigs != 0 {
		t.Fatalf("renews=%d badSigs=%d", w.count("/license/renew"), w.badSigs)
	}
	if w.count("/license/activate") != 1 {
		t.Fatal("renew should not re-activate")
	}
	if h.leases.lease == first {
		t.Fatal("lease not refreshed")
	}
	if w.lastRenew["lease_iat"].(float64) != float64(testNow.Unix()) ||
		w.lastRenew["lid"] != "lic_abcdef1234" {
		t.Fatalf("renew body = %v", w.lastRenew)
	}
	if st := h.m.Status(); st.State != StateActive {
		t.Fatalf("status = %+v", st)
	}
}

func TestManagerRenew401Reactivates(t *testing.T) {
	h := newHarness(t)
	h.run()
	h.clock.Advance(25 * time.Hour)
	h.worker.mu.Lock()
	h.worker.bound = false // binding transferred away
	h.worker.mu.Unlock()
	h.m.cycle(context.Background())
	if h.worker.count("/license/renew") != 1 ||
		h.worker.count("/license/activate") != 2 {
		t.Fatalf("renew=%d activate=%d",
			h.worker.count("/license/renew"),
			h.worker.count("/license/activate"))
	}
	if st := h.m.Status(); st.State != StateActive {
		t.Fatalf("status = %+v", st)
	}
}

func TestManagerRetryAfter(t *testing.T) {
	h := newHarness(t)
	h.worker.set(func(string) (int, map[string]any, map[string]string) {
		return 429, map[string]any{"error": "rate_limited"},
			map[string]string{"Retry-After": "7200"}
	})
	if d := h.run(); d != 2*time.Hour {
		t.Fatalf("delay = %v, want 2h", d)
	}
	h.worker.set(func(string) (int, map[string]any, map[string]string) {
		return 429, map[string]any{"error": "rate_limited"},
			map[string]string{"Retry-After": "5"}
	})
	// second failure -> 5m backoff
	if d := h.m.cycle(context.Background()); d != 5*time.Minute {
		t.Fatalf("delay = %v, want 5m", d)
	}
}

func TestManagerClockRollback(t *testing.T) {
	h := newHarness(t)
	h.run()
	h.clock.Advance(-3 * time.Hour)
	st := h.m.Status()
	if st.State != StateGrace || st.Reason == "" {
		t.Fatalf("status = %+v", st)
	}
	// A restart keeps the persisted guard.
	m := h.newManager(h.key)
	m.init(context.Background())
	if st := m.Status(); st.State != StateGrace {
		t.Fatalf("after restart: %+v", st)
	}
}
