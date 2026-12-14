//go:build licensetest

package health

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDebugGoroutinesIsOptIn(t *testing.T) {
	t.Setenv("KWATCH_DEBUG_GOROUTINES", "")
	off := http.NewServeMux()
	registerDebug(off)
	rec := httptest.NewRecorder()
	off.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/debug/goroutines", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unset: got %d, want 404", rec.Code)
	}

	t.Setenv("KWATCH_DEBUG_GOROUTINES", "true")
	on := http.NewServeMux()
	registerDebug(on)
	rec = httptest.NewRecorder()
	on.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/debug/goroutines", nil))
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), "goroutine ") {
		t.Fatalf("enabled: got %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	on.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost, "/debug/goroutines", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: got %d, want 405", rec.Code)
	}
}
