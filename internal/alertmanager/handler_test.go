package alertmanager

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testToken = "0123456789abcdef0123456789abcdef"

func newTestHandler(r *rig) *Handler {
	return NewHandler(testToken, 60, r.proc, r.clock.Now, nil)
}

func post(h http.Handler, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, Path, strings.NewReader(body))
	req.RemoteAddr = "10.1.1.1:5555"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const oneAlert = `{"version":"4","groupKey":"g","alerts":[{"status":` +
	`"firing","labels":{"alertname":"A","namespace":"shop",` +
	`"deployment":"api"},"fingerprint":"f1"}]}`

func TestHandlerRejectsMissingAndWrongBearer(t *testing.T) {
	h := newTestHandler(newRig(Options{}))
	wrong := strings.Repeat("x", len(testToken))
	for _, token := range []string{"", wrong} {
		rec := post(h, oneAlert, token)
		if rec.Code != 401 ||
			rec.Header().Get("WWW-Authenticate") != "Bearer" ||
			strings.TrimSpace(rec.Body.String()) !=
				`{"error":"unauthorized"}` {
			t.Fatalf("token %q: %d %q", token, rec.Code, rec.Body)
		}
	}
}

func TestHandlerLimitsFailedAuthentication(t *testing.T) {
	h := newTestHandler(newRig(Options{}))
	for i := 0; i < maxAuthFailures; i++ {
		if rec := post(h, oneAlert, "bad"); rec.Code != 401 {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	rec := post(h, oneAlert, testToken)
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("after failures: %d", rec.Code)
	}
}

func TestHandlerTransportErrors(t *testing.T) {
	h := newTestHandler(newRig(Options{}))
	get := httptest.NewRequest(http.MethodGet, Path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, get)
	if rec.Code != 405 {
		t.Fatalf("GET: %d", rec.Code)
	}
	big := `{"version":"4","pad":"` + strings.Repeat("a", maxBody) + `"}`
	if rec := post(h, big, testToken); rec.Code != 413 {
		t.Fatalf("big body: %d", rec.Code)
	}
	for _, body := range []string{"not json", `{"version":"3"}`} {
		rec := post(h, body, testToken)
		if rec.Code != 400 || strings.TrimSpace(rec.Body.String()) !=
			`{"error":"unsupported payload version"}` {
			t.Fatalf("%q: %d %q", body, rec.Code, rec.Body)
		}
	}
	rec = post(h, oneAlert, testToken)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) !=
		`{"accepted":1,"matched":1,"unmatched":0,"skipped":0}` {
		t.Fatalf("valid: %d %q", rec.Code, rec.Body)
	}
}

func TestHandlerOtherPathsAndDisabledAre404(t *testing.T) {
	r := newRig(Options{})
	off := NewHandler(testToken, 60, r.proc, r.clock.Now,
		func() bool { return false })
	if rec := post(off, oneAlert, testToken); rec.Code != 404 {
		t.Fatalf("disabled: %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()
	newTestHandler(r).ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("other path: %d", rec.Code)
	}
}

func TestHandlerRateLimitsRequestsPerAddress(t *testing.T) {
	r := newRig(Options{})
	h := NewHandler(testToken, 60, r.proc, r.clock.Now, nil)
	for i := 0; i < 60; i++ {
		if rec := post(h, oneAlert, testToken); rec.Code != 200 {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
	}
	rec := post(h, oneAlert, testToken)
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("61st: %d", rec.Code)
	}
	r.clock.advance(2 * time.Second)
	if rec := post(h, oneAlert, testToken); rec.Code != 200 {
		t.Fatalf("after refill: %d", rec.Code)
	}
}

func TestHandlerTokenWhitespaceIsIgnored(t *testing.T) {
	r := newRig(Options{})
	h := NewHandler(" "+testToken+"\n", 60, r.proc, r.clock.Now, nil)
	if rec := post(h, oneAlert, testToken); rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}
