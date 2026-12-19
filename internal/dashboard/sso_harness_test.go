package dashboard

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/clock"
)

// ssoRig is a dashboard server wired to a fake provider.
type ssoRig struct {
	t     *testing.T
	idp   *fakeIdP
	srv   *Server
	h     http.Handler
	store *memSessionStore
}

func ssoClock() clock.Clock {
	return clock.Func(func() time.Time { return ssoNow })
}

// newSSORig serves the dashboard with OIDC against a fake provider and
// the given allow rules. tweak may change the options first.
func newSSORig(
	t *testing.T, allow AllowRules, tweak func(*Options),
) *ssoRig {
	t.Helper()
	cheapChecks(t)
	idp := newFakeIdP(t)
	opts := Options{
		TrustedProxies: []string{"192.0.2.0/24"},
		Auth: AuthOptions{Allow: allow, OIDC: &OIDCOptions{
			Name: "Example", Issuer: idp.srv.URL, ClientID: fakeClientID,
			ClientSecret: fakeClientSecret, RedirectURL: fakeRedirect,
			Scopes: []string{"openid", "email", "profile", "groups"}}},
	}
	if tweak != nil {
		tweak(&opts)
	}
	s := NewServer(opts, ssoClock())
	store := &memSessionStore{}
	s.SetSessionStore(store)
	s.SetCredentials("api-token", "ABCD-EFGH-JKLM-NPQR")
	return &ssoRig{t: t, idp: idp, srv: s, h: s.Handler(), store: store}
}

func (r *ssoRig) do(req *http.Request) *httptest.ResponseRecorder {
	req.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, req)
	return w
}

// signIn runs the whole flow and returns the callback's response. The
// peer is a trusted proxy (192.0.2.1, httptest's default) that says
// https, as in a real deployment.
func (r *ssoRig) signIn(next string) *httptest.ResponseRecorder {
	r.t.Helper()
	login := httptest.NewRequest(http.MethodGet,
		"/auth/oidc/login?next="+url.QueryEscape(next), nil)
	w := r.do(login)
	if w.Code != http.StatusFound {
		r.t.Fatalf("login status = %d: %s", w.Code, w.Body)
	}
	cb := r.idp.authorize(r.t, w.Header().Get("Location"))
	return r.callback(cb, w.Result().Cookies())
}

func (r *ssoRig) callback(
	target string, cookies []*http.Cookie,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	return r.do(req)
}

func ssoSession(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie && c.MaxAge >= 0 && c.Value != "" {
			return c
		}
	}
	return nil
}

// get makes a signed-in request.
func (r *ssoRig) get(path string, c *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if c != nil {
		req.AddCookie(c)
	}
	return r.do(req)
}

func mustContain(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Fatalf("%q does not contain %q", got, want)
	}
}

// password signs in with the shared password.
func (r *ssoRig) password(pw string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/login",
		strings.NewReader(`{"password":"`+pw+`"}`))
	req.Header.Set("Content-Type", "application/json")
	return r.do(req)
}

// token makes a request with the bearer token.
func (r *ssoRig) token(tok string) int {
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	return r.do(req).Code
}
