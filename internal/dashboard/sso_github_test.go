package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

// fakeGitHub is a GitHub Enterprise Server with one account.
type fakeGitHub struct {
	srv       *httptest.Server
	challenge string
	emails    []map[string]any
	// members maps an API path to the membership state it answers.
	members map[string]string
	// status answers every membership question when set.
	status  int
	asked   []string
	revoked bool
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	g := &fakeGitHub{members: map[string]string{},
		emails: []map[string]any{{"email": "pat@home.test",
			"primary": true, "verified": true}}}
	mux := http.NewServeMux()
	mux.HandleFunc("/login/oauth/access_token", g.token)
	mux.HandleFunc("/api/v3/user", func(
		w http.ResponseWriter, r *http.Request,
	) {
		g.answer(w, r, map[string]any{"login": "pat", "name": "Pat"})
	})
	mux.HandleFunc("/api/v3/user/emails", func(
		w http.ResponseWriter, r *http.Request,
	) {
		g.answer(w, r, g.emails)
	})
	mux.HandleFunc("/api/v3/applications/app/token", func(
		w http.ResponseWriter, r *http.Request,
	) {
		id, secret, _ := r.BasicAuth()
		g.revoked = r.Method == http.MethodDelete && id == "app" &&
			secret == "app-secret"
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/v3/", g.membership)
	g.srv = httptest.NewServer(mux)
	t.Cleanup(g.srv.Close)
	return g
}

// token answers as GitHub does: 200 whatever happened, with the error
// in the body.
func (g *fakeGitHub) token(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/x-www-form-urlencoded")
	out := url.Values{"access_token": {"ghu_x"}, "token_type": {"bearer"}}
	if r.FormValue("code") != "good" ||
		r.FormValue("client_secret") != "app-secret" ||
		oauth2.S256ChallengeFromVerifier(
			r.FormValue("code_verifier")) != g.challenge {
		out = url.Values{"error": {"bad_verification_code"}}
	}
	_, _ = w.Write([]byte(out.Encode()))
}

func (g *fakeGitHub) answer(
	w http.ResponseWriter, r *http.Request, body any,
) {
	if r.Header.Get("Authorization") != "Bearer ghu_x" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (g *fakeGitHub) membership(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v3")
	g.asked = append(g.asked, path)
	state, ok := g.members[path]
	switch {
	case g.status != 0:
		w.WriteHeader(g.status)
	case !ok:
		w.WriteHeader(http.StatusNotFound)
	default:
		g.answer(w, r, map[string]any{"state": state})
	}
}

// githubSignIn runs the whole flow with this code.
func githubSignIn(
	t *testing.T, g *fakeGitHub, allow AllowRules, code string,
) (*ssoRig, *httptest.ResponseRecorder) {
	t.Helper()
	rig := newSSORig(t, allow, func(o *Options) {
		o.Auth.OIDC = nil
		o.Auth.GitHub = &GitHubOptions{URL: g.srv.URL + "/",
			ClientID: "app", ClientSecret: "app-secret",
			RedirectURL: "https://kwatch.example.com/auth/github/callback"}
	})
	w := rig.do(httptest.NewRequest(http.MethodGet,
		"/auth/github/login?next=/issues", nil))
	at, err := url.Parse(w.Header().Get("Location"))
	if err != nil || w.Code != http.StatusFound ||
		at.Path != "/login/oauth/authorize" {
		t.Fatalf("login: %d to %s", w.Code, w.Header().Get("Location"))
	}
	g.challenge = at.Query().Get("code_challenge")
	back := "/auth/github/callback?" + url.Values{"code": {code},
		"state": {at.Query().Get("state")}}.Encode()
	return rig, rig.callback(back, w.Result().Cookies())
}

func TestGitHubSignIn(t *testing.T) {
	const org = "/user/memberships/orgs/acme"
	const team = "/orgs/acme/teams/platform/memberships/pat"
	work := []map[string]any{
		{"email": "pat@home.test", "primary": true, "verified": true},
		{"email": "Pat@Example.com", "verified": true}}
	unproven := []map[string]any{
		{"email": "pat@home.test", "primary": true, "verified": true},
		{"email": "pat@example.com", "verified": false}}
	for name, tc := range map[string]struct {
		allow   AllowRules
		members map[string]string
		emails  []map[string]any
		status  int
		code    string
		want    string
	}{
		"member of the organization": {
			allow:   AllowRules{Groups: []string{"acme"}},
			members: map[string]string{org: "active"}},
		"member of the team": {
			allow:   AllowRules{Groups: []string{"acme/platform"}},
			members: map[string]string{team: "active"}},
		"organization but not the team": {
			allow:   AllowRules{Groups: []string{"acme/platform"}},
			members: map[string]string{org: "active"},
			want:    reasonSSODenied},
		"invited, not joined": {
			allow:   AllowRules{Groups: []string{"acme"}},
			members: map[string]string{org: "pending"},
			want:    reasonSSODenied},
		"app may not look": {
			allow:  AllowRules{Groups: []string{"acme"}},
			status: http.StatusForbidden, want: reasonSSODenied},
		"GitHub is down": {
			allow:  AllowRules{Groups: []string{"acme"}},
			status: http.StatusBadGateway, want: reasonSSOFailed},
		"verified work address": {
			allow:  AllowRules{Domains: []string{"example.com"}},
			emails: work},
		"address nobody verified": {
			allow:  AllowRules{Domains: []string{"example.com"}},
			emails: unproven, want: reasonSSODenied},
		"refused code": {
			allow:   AllowRules{Groups: []string{"acme"}},
			members: map[string]string{org: "active"},
			code:    "bad", want: reasonSSOFailed},
	} {
		t.Run(name, func(t *testing.T) {
			g := newFakeGitHub(t)
			g.members, g.status = tc.members, tc.status
			if tc.emails != nil {
				g.emails = tc.emails
			}
			code := tc.code
			if code == "" {
				code = "good"
			}
			_, w := githubSignIn(t, g, tc.allow, code)
			in := ssoSession(w) != nil
			to := w.Header().Get("Location")
			if in != (tc.want == "") ||
				tc.want != "" && !strings.Contains(to, tc.want) {
				t.Fatalf("signed in = %v, sent to %s", in, to)
			}
			if tc.code == "" && !g.revoked {
				t.Error("the person's token was not revoked")
			}
		})
	}
}

// TestGitHubSessionIsNamed: the session answers as the person, and the
// page's button leads to GitHub.
func TestGitHubSessionIsNamed(t *testing.T) {
	g := newFakeGitHub(t)
	g.members["/user/memberships/orgs/acme"] = "active"
	rig, w := githubSignIn(t, g,
		AllowRules{Groups: []string{"acme", "other"}}, "good")
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.AddCookie(ssoSession(w))
	var me meResponse
	if err := json.Unmarshal(rig.do(req).Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if me.Method != MethodGitHub || me.Email != "pat@home.test" ||
		me.Name != "Pat" || !me.CanSignOut {
		t.Errorf("me = %+v", me)
	}
	if len(g.asked) != 1 {
		t.Errorf("asked GitHub more than it had to: %v", g.asked)
	}
	sso := rig.srv.auth.authInfo().SSO
	if sso.Name != "GitHub" || sso.URL != githubLoginPath {
		t.Errorf("button = %+v", sso)
	}
}

func TestGitHubAPIAddress(t *testing.T) {
	for base, want := range map[string]string{
		publicGitHub:                 "https://api.github.com",
		"https://acme.ghe.com":       "https://api.acme.ghe.com",
		"https://github.example.com": "https://github.example.com/api/v3",
	} {
		if got := githubAPI(base); got != want {
			t.Errorf("%s: %s, want %s", base, got, want)
		}
	}
}
