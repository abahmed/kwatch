package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var allowExample = AllowRules{Domains: []string{"example.com"}}

func TestOIDCSignInSucceeds(t *testing.T) {
	logs := captureLog(t)
	rig := newSSORig(t, allowExample, nil)
	w := rig.signIn("/issues?status=resolved")
	if w.Code != http.StatusSeeOther ||
		w.Header().Get("Location") != "/issues?status=resolved" {
		t.Fatalf("callback = %d %q", w.Code, w.Header().Get("Location"))
	}
	c := ssoSession(w)
	if c == nil || !c.HttpOnly || !c.Secure ||
		c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie = %+v", c)
	}
	if !rig.idp.pkceOK || !rig.idp.secretOK {
		t.Fatalf("pkce = %v, secret = %v", rig.idp.pkceOK, rig.idp.secretOK)
	}
	me := rig.get("/api/me", c)
	var got meResponse
	if err := json.Unmarshal(me.Body.Bytes(), &got); err != nil ||
		got.Email != "alice@example.com" || got.Method != MethodOIDC ||
		!got.CanSignOut || got.Name != "Alice Example" {
		t.Fatalf("/api/me = %d %s", me.Code, me.Body)
	}
	if rig.get("/api/session", c).Code != http.StatusNoContent {
		t.Fatal("the session does not open /api/session")
	}
	if rig.get("/api/session", nil).Body.String() == "" {
		t.Fatal("no answer for a visitor")
	}
	logsText := logs.String()
	mustContain(t, logsText, "alice@example.com")
	mustContain(t, logsText, "method=\"oidc\"")
}

// No token of the provider reaches the state file or the log.
func TestOIDCKeepsNoProviderTokens(t *testing.T) {
	logs := captureLog(t)
	rig := newSSORig(t, allowExample, nil)
	c := ssoSession(rig.signIn("/"))
	rig.get("/api/me", c)
	stored := string(rig.store.raw)
	for _, secret := range []string{"ACCESS-TOKEN-VALUE",
		"REFRESH-TOKEN-VALUE", fakeClientSecret, rig.idp.verifier} {
		if strings.Contains(stored, secret) ||
			strings.Contains(logs.String(), secret) {
			t.Fatalf("%q reached the state file or the log", secret)
		}
	}
	st := rig.store.state(t)
	var users int
	for _, u := range st.Users {
		users++
		if u.Email != "alice@example.com" || u.Method != MethodOIDC ||
			len(u.Groups) != 2 {
			t.Fatalf("stored user = %+v", u)
		}
	}
	if users != 1 {
		t.Fatalf("users stored = %d, want 1", users)
	}
}

// Each way a token can be wrong is refused: the person is not signed
// in, and the log says why without the token.
func TestOIDCRefusesBadIDTokens(t *testing.T) {
	cases := []struct {
		name string
		edit func(p *fakeIdP)
	}{
		{"wrong audience", func(p *fakeIdP) {
			p.claims = func(c map[string]any) { c["aud"] = "other-app" }
		}},
		{"wrong issuer", func(p *fakeIdP) {
			p.claims = func(c map[string]any) {
				c["iss"] = "https://evil.example.net"
			}
		}},
		{"expired", func(p *fakeIdP) {
			p.claims = func(c map[string]any) {
				c["exp"] = ssoNow.Add(-time.Minute).Unix()
			}
		}},
		{"wrong signature", func(p *fakeIdP) {
			p.signKey = newFakeIdP(t).key
		}},
		{"unknown kid", func(p *fakeIdP) { p.signKid = "not-published" }},
		{"wrong nonce", func(p *fakeIdP) {
			p.claims = func(c map[string]any) { c["nonce"] = "replayed" }
		}},
		{"unverified email", func(p *fakeIdP) {
			p.claims = func(c map[string]any) { c["email_verified"] = false }
		}},
		{"no email", func(p *fakeIdP) {
			p.claims = func(c map[string]any) { delete(c, "email") }
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rig := newSSORig(t, allowExample, nil)
			tc.edit(rig.idp)
			w := rig.signIn("/")
			if ssoSession(w) != nil ||
				w.Header().Get("Location") != "/signin?reason=sso_failed" {
				t.Fatalf("got %d %q cookie=%v", w.Code,
					w.Header().Get("Location"), ssoSession(w))
			}
		})
	}
}

// A callback whose state is not the one this browser started is
// refused before the provider is asked anything.
func TestOIDCRefusesABadState(t *testing.T) {
	rig := newSSORig(t, allowExample, nil)
	login := rig.get("/auth/oidc/login", nil)
	cb := rig.idp.authorize(t, login.Header().Get("Location"))
	cb = strings.Replace(cb, "state=", "state=x", 1)
	w := rig.callback(cb, login.Result().Cookies())
	if w.Header().Get("Location") != "/signin?reason=sso_failed" ||
		ssoSession(w) != nil || rig.idp.exchange != 0 {
		t.Fatalf("bad state: %d %q exchanges=%d", w.Code,
			w.Header().Get("Location"), rig.idp.exchange)
	}
}

// A callback without this browser's flow cookie (another browser, a
// cookie that changed or expired) does not sign anyone in.
func TestOIDCRefusesAMissingOrChangedFlow(t *testing.T) {
	rig := newSSORig(t, allowExample, nil)
	login := rig.get("/auth/oidc/login", nil)
	cb := rig.idp.authorize(t, login.Header().Get("Location"))
	tampered := login.Result().Cookies()
	tampered[0].Value = "x" + tampered[0].Value
	for name, cookies := range map[string][]*http.Cookie{
		"none": nil, "tampered": tampered} {
		w := rig.callback(cb, cookies)
		if w.Header().Get("Location") != "/signin?reason=sso_expired" ||
			ssoSession(w) != nil {
			t.Fatalf("%s: %d %q", name, w.Code, w.Header().Get("Location"))
		}
	}
	if rig.idp.exchange != 0 {
		t.Fatal("the provider was asked with no valid flow")
	}
}

func TestOIDCFlowCookieIsLaxAndNarrow(t *testing.T) {
	rig := newSSORig(t, allowExample, nil)
	login := rig.get("/auth/oidc/login", nil)
	c := login.Result().Cookies()[0]
	if c.Name != flowCookie || c.SameSite != http.SameSiteLaxMode ||
		!c.HttpOnly || !c.Secure || c.Path != oidcCallbackPath {
		t.Fatalf("flow cookie = %+v", c)
	}
}

func TestOIDCNextCannotLeaveTheSite(t *testing.T) {
	for _, next := range []string{"//evil.example.net/x",
		"https://evil.example.net", "/\\evil.example.net", "evil",
		"/ok\r\nX: y", "/auth/oidc/login", ""} {
		if got := safeNextPath(next); got != "/" {
			t.Errorf("safeNextPath(%q) = %q, want /", next, got)
		}
	}
	if got := safeNextPath("/issues/abc?x=1"); got != "/issues/abc?x=1" {
		t.Fatalf("a plain path changed: %q", got)
	}
}

func TestOIDCSignedOutAnswerListsTheMethods(t *testing.T) {
	rig := newSSORig(t, allowExample, nil)
	w := rig.get("/api/session", nil)
	want := `{"signedIn":false,"auth":{"password":true,"sso":` +
		`{"name":"Example","url":"/auth/oidc/login"}}}`
	if strings.TrimSpace(w.Body.String()) != want {
		t.Fatalf("body = %s", w.Body)
	}
}

// Without single sign-on the answers are what they always were.
func TestNoSSOKeepsTheOldAnswers(t *testing.T) {
	s := NewServer(Options{}, ssoClock())
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if strings.TrimSpace(w.Body.String()) != `{"signedIn":false}` {
		t.Fatalf("body = %s", w.Body)
	}
	for _, path := range []string{"/auth/oidc/login",
		"/auth/oidc/callback"} {
		w = httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest(
			http.MethodGet, path, nil))
		if w.Code == http.StatusFound || w.Code == http.StatusSeeOther {
			t.Fatalf("%s redirects with no OIDC configured", path)
		}
	}
}

func TestSignOutEndsAnOIDCSessionAndIsLogged(t *testing.T) {
	logs := captureLog(t)
	rig := newSSORig(t, allowExample, nil)
	c := ssoSession(rig.signIn("/"))
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.AddCookie(c)
	if w := rig.do(req); w.Code != http.StatusNoContent {
		t.Fatalf("logout = %d", w.Code)
	}
	if rig.get("/api/me", c).Code != http.StatusUnauthorized {
		t.Fatal("the session still works after sign-out")
	}
	mustContain(t, logs.String(), "dashboard sign-out")
	mustContain(t, logs.String(), "alice@example.com")
}
