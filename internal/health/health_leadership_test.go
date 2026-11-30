package health

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
)

func TestHealthHidesPodIdentityAndRawLossReason(t *testing.T) {
	h := NewHealthServerWithClock(config.HealthCheck{}, clock.RealClock{})
	h.SetLeadership(LeadershipStatus{
		Role: "stopped", Identity: "kwatch-7f9-abcde",
		LossReason: "lease prod/kwatch-lock lost to pod-x",
	})
	w := httptest.NewRecorder()
	h.healthHandler(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	body := w.Body.String()
	for _, leak := range []string{"kwatch-7f9", "prod/", "pod-x"} {
		if strings.Contains(body, leak) {
			t.Errorf("/health leaks %q: %s", leak, body)
		}
	}
	if !strings.Contains(body, "component_failed") {
		t.Errorf("want a reason code in %s", body)
	}
}

func TestComponentErrorShowsOnlyReasonCode(t *testing.T) {
	h := NewHealthServerWithClock(config.HealthCheck{}, clock.RealClock{})
	h.SetComponentError("watcher",
		errString("list pods in ns payments: forbidden"))
	w := httptest.NewRecorder()
	h.healthHandler(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	if strings.Contains(w.Body.String(), "payments") {
		t.Fatalf("/health leaks the error: %s", w.Body.String())
	}
}

type errString string

func (e errString) Error() string { return string(e) }
