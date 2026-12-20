package dashboard

import (
	"net/http"
	"testing"
)

// signedInAs reports whether the flow ended in a session.
func (r *ssoRig) signedInAs() bool {
	return ssoSession(r.signIn("/")) != nil
}

func TestOIDCAllowRules(t *testing.T) {
	cases := []struct {
		name   string
		allow  AllowRules
		claims func(c map[string]any)
		want   bool
	}{
		{"email", AllowRules{Emails: []string{"ALICE@example.com"}}, nil,
			true},
		{"other email", AllowRules{Emails: []string{"bob@example.com"}},
			nil, false},
		{"domain", AllowRules{Domains: []string{"@Example.com"}}, nil, true},
		{"other domain", AllowRules{Domains: []string{"example.org"}},
			nil, false},
		{"suffix of a domain is not the domain",
			AllowRules{Domains: []string{"example.com"}},
			func(c map[string]any) { c["email"] = "a@evil-example.com" },
			false},
		{"subdomain is not the domain",
			AllowRules{Domains: []string{"example.com"}},
			func(c map[string]any) { c["email"] = "a@mail.example.com" },
			false},
		{"group", AllowRules{Groups: []string{"sre"}}, nil, true},
		{"group is case sensitive", AllowRules{Groups: []string{"SRE"}},
			nil, false},
		{"missing group", AllowRules{Groups: []string{"ops"}}, nil, false},
		{"no groups claim", AllowRules{Groups: []string{"sre"}},
			func(c map[string]any) { delete(c, "groups") }, false},
		{"no rule at all", AllowRules{}, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rig := newSSORig(t, tc.allow, nil)
			rig.idp.claims = tc.claims
			if got := rig.signedInAs(); got != tc.want {
				t.Fatalf("signed in = %v, want %v", got, tc.want)
			}
		})
	}
}

// A refusal says who and why in the log, and sends the person to a page
// that says they are not allowed.
func TestOIDCRefusalNamesThePersonAndTheReason(t *testing.T) {
	logs := captureLog(t)
	rig := newSSORig(t, AllowRules{Groups: []string{"ops"}}, nil)
	w := rig.signIn("/")
	if w.Header().Get("Location") != "/signin?reason=sso_denied" {
		t.Fatalf("location = %q", w.Header().Get("Location"))
	}
	mustContain(t, logs.String(), "dashboard sign-in refused")
	mustContain(t, logs.String(), "alice@example.com")
	mustContain(t, logs.String(), "no allow rule matches")
}

// Entra says the groups exist but does not send them when there are
// too many. A group rule cannot be checked then, so it never matches;
// an email or domain rule still does.
func TestOIDCGroupsOverage(t *testing.T) {
	overage := func(c map[string]any) {
		delete(c, "groups")
		c["_claim_names"] = map[string]any{"groups": "src1"}
		c["_claim_sources"] = map[string]any{"src1": map[string]any{
			"endpoint": "https://graph.example.net/users/u/getMemberObjects"}}
	}
	logs := captureLog(t)
	rig := newSSORig(t, AllowRules{Groups: []string{"sre"}}, nil)
	rig.idp.claims = overage
	if rig.signedInAs() {
		t.Fatal("a group rule matched groups that were never sent")
	}
	mustContain(t, logs.String(), "overage")

	rig = newSSORig(t, AllowRules{Groups: []string{"sre"},
		Domains: []string{"example.com"}}, nil)
	rig.idp.claims = overage
	if !rig.signedInAs() {
		t.Fatal("a domain rule should still let the person in")
	}
}

func TestOIDCGroupsAreBounded(t *testing.T) {
	rig := newSSORig(t, AllowRules{Groups: []string{"needed"}}, nil)
	rig.idp.claims = func(c map[string]any) {
		var many []string
		for i := range 500 {
			many = append(many, "group-"+string(rune('a'+i%26))+
				string(rune('a'+i/26%26)))
		}
		c["groups"] = append(many, "needed")
	}
	c := ssoSession(rig.signIn("/"))
	if c == nil {
		t.Fatal("the group that counts was cut")
	}
	for _, u := range rig.store.state(t).Users {
		if len(u.Groups) > maxStoredGroups || u.Groups[0] != "needed" {
			t.Fatalf("stored groups = %d, first %q", len(u.Groups),
				u.Groups[0])
		}
	}
}

// Rules are applied again on every request: a tighter rule after a
// restart ends the sessions of people it no longer allows, although
// their session is still stored.
func TestTighterRulesEndStoredSessions(t *testing.T) {
	rig := newSSORig(t, allowExample, nil)
	c := ssoSession(rig.signIn("/"))
	if rig.get("/api/me", c).Code != http.StatusOK {
		t.Fatal("the session does not work")
	}
	tight := NewServer(Options{TrustedProxies: []string{"192.0.2.0/24"},
		Auth: AuthOptions{
			Allow: AllowRules{Emails: []string{"bob@example.com"}},
			OIDC: &OIDCOptions{Issuer: rig.idp.srv.URL,
				ClientID: fakeClientID, RedirectURL: fakeRedirect}}},
		ssoClock())
	tight.SetCredentials("api-token", "ABCD-EFGH-JKLM-NPQR")
	tight.SetSessionStore(rig.store)
	rig.h = tight.Handler()
	if got := rig.get("/api/me", c).Code; got != http.StatusUnauthorized {
		t.Fatalf("after tightening: %d, want 401", got)
	}
}

// The person survives a restart over the same state file.
func TestOIDCSessionSurvivesARestart(t *testing.T) {
	rig := newSSORig(t, allowExample, nil)
	c := ssoSession(rig.signIn("/"))
	again := NewServer(Options{TrustedProxies: []string{"192.0.2.0/24"},
		Auth: AuthOptions{Allow: allowExample, OIDC: &OIDCOptions{
			Issuer: rig.idp.srv.URL, ClientID: fakeClientID,
			RedirectURL: fakeRedirect}}}, ssoClock())
	again.SetCredentials("api-token", "ABCD-EFGH-JKLM-NPQR")
	again.SetSessionStore(rig.store)
	rig.h = again.Handler()
	me := rig.get("/api/me", c)
	if me.Code != http.StatusOK {
		t.Fatalf("after restart: %d %s", me.Code, me.Body)
	}
	mustContain(t, me.Body.String(), "alice@example.com")
}

// With OIDC off, a session that says it is a single sign-on session is
// worth nothing, and an SSO session is never a password session.
func TestSSOSessionNeedsOIDC(t *testing.T) {
	rig := newSSORig(t, allowExample, nil)
	c := ssoSession(rig.signIn("/"))
	plain := NewServer(Options{TrustedProxies: []string{"192.0.2.0/24"}},
		ssoClock())
	plain.SetCredentials("api-token", "ABCD-EFGH-JKLM-NPQR")
	plain.SetSessionStore(rig.store)
	rig.h = plain.Handler()
	if got := rig.get("/api/me", c).Code; got != http.StatusUnauthorized {
		t.Fatalf("without OIDC: %d, want 401", got)
	}
}

// The password still works beside single sign-on, and the bearer token
// is unchanged.
func TestPasswordAndTokenStillWorkBesideSSO(t *testing.T) {
	logs := captureLog(t)
	rig := newSSORig(t, allowExample, nil)
	w := rig.password("ABCD-EFGH-JKLM-NPQR")
	if w.Code != http.StatusNoContent {
		t.Fatalf("password sign-in = %d", w.Code)
	}
	if got := rig.token("api-token"); got != http.StatusNoContent {
		t.Fatalf("token = %d", got)
	}
	mustContain(t, logs.String(), `method="password"`)
}

func TestPasswordDisabledRefusesPasswordSignIn(t *testing.T) {
	rig := newSSORig(t, allowExample, func(o *Options) {
		o.Auth.NoPassword = true
	})
	w := rig.password("ABCD-EFGH-JKLM-NPQR")
	if w.Code != http.StatusForbidden || sessionNone(w) == false {
		t.Fatalf("password sign-in = %d %s", w.Code, w.Body)
	}
	if got := rig.token("api-token"); got != http.StatusNoContent {
		t.Fatalf("the token must still work: %d", got)
	}
	body := rig.get("/api/session", nil).Body.String()
	mustContain(t, body, `"password":false`)
	if c := ssoSession(rig.signIn("/")); c == nil ||
		rig.get("/api/me", c).Code != http.StatusOK {
		t.Fatal("single sign-on must work with the password off")
	}
}

func sessionNone(w interface{ Result() *http.Response }) bool {
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			return false
		}
	}
	return true
}

// A password session made while the password was on stops working when
// it is turned off.
func TestPasswordSessionsStopWhenThePasswordIsTurnedOff(t *testing.T) {
	rig := newSSORig(t, allowExample, nil)
	c := ssoSession(rig.password("ABCD-EFGH-JKLM-NPQR"))
	if c == nil || rig.get("/api/me", c).Code != http.StatusOK {
		t.Fatal("password session does not work")
	}
	off := NewServer(Options{TrustedProxies: []string{"192.0.2.0/24"},
		Auth: AuthOptions{NoPassword: true, Allow: allowExample,
			OIDC: &OIDCOptions{Issuer: rig.idp.srv.URL,
				ClientID: fakeClientID, RedirectURL: fakeRedirect}}},
		ssoClock())
	off.SetCredentials("api-token", "ABCD-EFGH-JKLM-NPQR")
	off.SetSessionStore(rig.store)
	rig.h = off.Handler()
	if got := rig.get("/api/me", c).Code; got != http.StatusUnauthorized {
		t.Fatalf("password session with the password off: %d", got)
	}
}
