package health

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A kwatch that does not watch says why on both endpoints; one that
// watches says it only on /health, whatever else keeps it from ready.
func TestLicenseLineIsOnHealthAndExplainsNotReady(t *testing.T) {
	h := newStatusServer()
	handler := map[string]http.HandlerFunc{
		"/readyz": h.readyzHandler, "/health": h.healthHandler,
		"/availabilityz": h.availabilityzHandler,
	}
	body := func(path string) string {
		w := httptest.NewRecorder()
		handler[path](w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Body.String()
	}
	if got := body("/readyz"); got != "not ready" {
		t.Fatalf("readyz = %q", got)
	}
	if strings.Contains(body("/health"), "license") {
		t.Fatal("no line, no license field")
	}
	h.SetLicenseLine("not ready: no license key")
	if got := body("/readyz"); got != "not ready: no license key" {
		t.Fatalf("readyz = %q", got)
	}
	h.SetLeadership(LeadershipStatus{Role: "leader"})
	if got := body("/availabilityz"); got != "not ready: no license key" {
		t.Fatalf("availabilityz = %q", got)
	}
	h.SetLicenseLine("license not renewed since 4 March")
	if got := body("/availabilityz"); got != "OK" {
		t.Fatalf("availabilityz = %q", got)
	}
	if got := body("/readyz"); got != "not ready" {
		t.Fatalf("readyz = %q", got)
	}
	if !strings.Contains(body("/health"), "not renewed since 4 March") {
		t.Fatalf("health = %s", body("/health"))
	}
}
