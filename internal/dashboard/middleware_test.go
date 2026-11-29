package dashboard

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/status"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	klog.LogToStderr(false)
	klog.SetOutput(&out)
	t.Cleanup(func() {
		klog.Flush()
		klog.SetOutput(nil)
		klog.LogToStderr(true)
	})
	return &out
}

func TestSecurityHeadersAreOnEveryResponse(t *testing.T) {
	s := newTestServer()
	unauth := call(t, s, http.MethodGet, "/api/status", "")
	missing := get(t, s, "/nope")
	for range 10 {
		call(t, s, http.MethodGet, "/api/status", "wrong")
	}
	limited := call(t, s, http.MethodGet, "/api/status", "wrong")

	for name, w := range map[string]*http.Response{
		"401": unauth.Result(), "404": missing.Result(),
		"429": limited.Result(), "200": get(t, s, "/api/status").Result(),
	} {
		h := w.Header
		if h.Get("X-Content-Type-Options") != "nosniff" ||
			h.Get("X-Frame-Options") != "DENY" ||
			h.Get("Cache-Control") != "no-store" ||
			h.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s (status %d) headers = %v", name, w.StatusCode, h)
		}
	}
	if limited.Code != http.StatusTooManyRequests {
		t.Errorf("limited status = %d", limited.Code)
	}
}

// A refused request is logged at the default level with host, path and
// status; a successful read (a page polling) and a 401 or 404 anyone can
// cause at will are not, so they cannot drown the rest of the log. The
// token is never logged.
func TestAccessLogNamesHostPathAndStatusButNotTheToken(t *testing.T) {
	out := captureLog(t)
	s := newTestServer()

	get(t, s, "/api/status")
	get(t, s, "/nope")
	for range maxFailures {
		call(t, s, http.MethodGet, "/api/status", "wrong-token")
	}
	call(t, s, http.MethodGet, "/api/status", "wrong-token")
	klog.Flush()

	logged := out.String()
	for _, quiet := range []string{"status=200", "status=401",
		"status=404"} {
		if strings.Contains(logged, quiet) {
			t.Errorf("%s is logged at the default level: %s", quiet,
				logged)
		}
	}
	for _, want := range []string{`"dashboard request"`,
		`path="/api/status"`, "status=429", `remote="192.0.2.1"`} {
		if !strings.Contains(logged, want) {
			t.Errorf("log missing %s: %s", want, logged)
		}
	}
	if strings.Contains(logged, testToken) ||
		strings.Contains(logged, "Authorization") {
		t.Errorf("log carries the token: %s", logged)
	}
}

func TestSourcesCanChangeWhileRequestsAreServed(t *testing.T) {
	s := newTestServer(testIncident("a", "shop", 0))
	reader := &fakeIncidents{items: nil}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 200 {
			s.SetIncidents(nil)
			s.SetStatus(nil)
			s.SetDeliveryHealth(nil)
			s.SetIncidents(reader)
			s.SetStatus(func() status.Report { return status.Report{} })
		}
	}()
	go func() {
		defer wg.Done()
		for range 200 {
			for _, path := range []string{"/api/incidents",
				"/api/incidents/a", "/api/status"} {
				code := get(t, s, path).Code
				if code >= 500 && code != http.StatusServiceUnavailable {
					t.Errorf("%s: status %d", path, code)
				}
			}
		}
	}()
	wg.Wait()
}

// A routine poll (POST /api/push/status, every 30 s per open browser)
// that succeeds is not logged at the default level; its failures are,
// and so is a successful POST to any other path.
func TestAccessLogLeavesOutRoutinePolls(t *testing.T) {
	out := captureLog(t)
	for _, c := range []struct {
		path   string
		status int
	}{
		{"/api/push/status", http.StatusOK},
		{"/api/push/status", http.StatusServiceUnavailable},
		{"/api/push/status", http.StatusBadRequest},
		{"/api/push", http.StatusCreated},
	} {
		h := accessLog(http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
			}))
		req := httptest.NewRequest(http.MethodPost, c.path, nil)
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	klog.Flush()
	logged := out.String()
	if strings.Contains(logged, "status=200") {
		t.Errorf("a successful push status poll is logged: %s", logged)
	}
	for _, want := range []string{"status=503", "status=400",
		`path="/api/push" status=201`} {
		if !strings.Contains(logged, want) {
			t.Errorf("log missing %s: %s", want, logged)
		}
	}
}
