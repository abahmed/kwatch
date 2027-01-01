package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAskHandlerRefuses(t *testing.T) {
	ok := `{"q":"is api ok"}`
	for name, c := range map[string]struct {
		body   string
		header map[string]string
		code   int
	}{
		"no sign in": {ok, map[string]string{"Authorization": ""}, 401},
		"other origin": {ok,
			map[string]string{"Origin": "https://evil.example"}, 403},
		"not json":   {ok, map[string]string{"Content-Type": "text/plain"}, 400},
		"bad body":   {"{", nil, 400},
		"empty":      {`{"q":"  "}`, nil, 400},
		"bad choice": {`{"q":"api","as":"poem"}`, nil, 400},
		"too long":   {`{"q":"` + strings.Repeat("a", 301) + `"}`, nil, 400},
		"big body":   {strings.Repeat(" ", 4096) + ok, nil, 400},
	} {
		t.Run(name, func(t *testing.T) {
			s := askServer(t, sure("problems"))
			if w := post(s, "/api/ask", c.body, c.header); w.Code != c.code {
				t.Errorf("code %d, want %d: %s", w.Code, c.code, w.Body)
			}
		})
	}
}

func TestAskHandlerOff(t *testing.T) {
	s := askServer(t, nil)
	w := post(s, "/api/ask", `{"q":"is api ok"}`, nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("code %d", w.Code)
	}
	if s.asksQuestions() {
		t.Error("the box is on without a model")
	}
}

func TestAskHandlerOnlyPost(t *testing.T) {
	s := askServer(t, sure("problems"))
	w := call(t, s, http.MethodGet, "/api/ask", testToken)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("code %d", w.Code)
	}
}

func TestAskHandlerBusy(t *testing.T) {
	s := askServer(t, sure("problems"))
	s.ask.asking.Store(maxAsking)
	w := post(s, "/api/ask", `{"q":"is api ok"}`, nil)
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("code %d", w.Code)
	}
	if got := s.ask.asking.Load(); got != maxAsking {
		t.Errorf("asking %d", got)
	}
}

func TestAskHandlerStopsWaitingWhenCancelled(t *testing.T) {
	s := askServer(t, sure("problems"))
	s.ask.turn <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/ask",
		strings.NewReader(`{"q":"is api ok"}`))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests || s.ask.asking.Load() != 0 {
		t.Errorf("code %d, asking %d", w.Code, s.ask.asking.Load())
	}
}
