package health

import (
	"net/http/httptest"
	"testing"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
)

func metricsWith(h *HealthServer, path, auth string) int {
	r := httptest.NewRequest("GET", path, nil)
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	newServeMux(h).ServeHTTP(w, r)
	return w.Code
}

func TestMetricsTokenRequiresBearer(t *testing.T) {
	h := NewHealthServerWithClock(
		config.HealthCheck{MetricsToken: "s3cret\n"}, clock.RealClock{})
	cases := []struct {
		name, auth string
		want       int
	}{
		{"none", "", 401},
		{"wrong", "Bearer nope", 401},
		{"basic", "Basic s3cret", 401},
		{"right", "Bearer s3cret", 200},
	}
	for _, c := range cases {
		if got := metricsWith(h, "/metrics", c.auth); got != c.want {
			t.Errorf("%s: /metrics = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestMetricsTokenLeavesProbesOpen(t *testing.T) {
	h := NewHealthServerWithClock(
		config.HealthCheck{MetricsToken: "x"}, clock.RealClock{})
	for _, p := range []string{"/healthz", "/readyz", "/health"} {
		if got := metricsWith(h, p, ""); got == 401 {
			t.Errorf("%s = 401, want it open", p)
		}
	}
}

func TestMetricsOpenWithoutToken(t *testing.T) {
	h := NewHealthServerWithClock(config.HealthCheck{}, clock.RealClock{})
	if got := metricsWith(h, "/metrics", ""); got != 200 {
		t.Fatalf("/metrics = %d, want 200", got)
	}
}

// A token read from a mounted Secret file (${file:...}) usually ends in a
// newline; the configured side is trimmed like the presented one.
func TestMetricsTokenFromAFileMatchesWithoutItsNewline(t *testing.T) {
	h := NewHealthServerWithClock(
		config.HealthCheck{MetricsToken: " s3cret\r\n"}, clock.RealClock{})
	for _, auth := range []string{"Bearer s3cret", "Bearer s3cret\n"} {
		if got := metricsWith(h, "/metrics", auth); got != 200 {
			t.Errorf("%q: /metrics = %d, want 200", auth, got)
		}
	}
}
