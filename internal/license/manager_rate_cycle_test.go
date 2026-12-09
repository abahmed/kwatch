package license

import (
	"context"
	"testing"
)

func TestCyclePublishesTheRateLimitItJustHit(t *testing.T) {
	h := newHarness(t)
	h.worker.override = func(string) (int, map[string]any,
		map[string]string) {
		return 429, map[string]any{"error": "rate_limited"},
			map[string]string{"Retry-After": "600"}
	}
	h.m.init(context.Background())
	h.m.cycle(context.Background())
	// What the cycle itself published, not a later live Status call.
	h.m.mu.Lock()
	st := h.m.last
	h.m.mu.Unlock()
	if st.RateLimitedUntil.IsZero() {
		t.Fatalf("rate limit not published: %+v", st)
	}
}
