package dashboard

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// An unverified email is refused whatever way the provider says so
// and whichever claim the address is read from.
func TestUnverifiedEmailIsRefused(t *testing.T) {
	for _, verified := range []any{false, "false", "False", " FALSE ", "0",
		float64(0)} {
		for _, names := range []claimNames{{}, {email: "upn"},
			{email: "preferred_username"}} {
			claims := map[string]any{"email": "a@example.com",
				"upn": "a@example.com", "preferred_username": "a@example.com",
				"email_verified": verified}
			if _, err := identityFromClaims(claims, names,
				MethodOIDC); err == nil {
				t.Errorf("email_verified %#v with %+v was accepted",
					verified, names)
			}
		}
	}
	for _, verified := range []any{true, "true", float64(1), nil} {
		claims := map[string]any{"email": "a@example.com"}
		if verified != nil {
			claims["email_verified"] = verified
		}
		if _, err := identityFromClaims(claims, claimNames{},
			MethodOIDC); err != nil {
			t.Errorf("email_verified %#v was refused: %v", verified, err)
		}
	}
}

// Cognito and the AWS load balancer send the flag as a string; a
// self-registered address must not match a domain rule.
func TestProxyRefusesAStringEmailVerifiedFalse(t *testing.T) {
	rig := newProxyRig(t, "assertion", nil)
	for _, v := range []any{"false", false} {
		tok := rig.assertion(func(c map[string]any) {
			c["email_verified"] = v
		})
		if got := rig.request(trustedPeer, assertionHdr, tok).Code; got !=
			http.StatusUnauthorized {
			t.Errorf("email_verified %#v = %d, want 401", v, got)
		}
	}
	tok := rig.assertion(func(c map[string]any) { c["email_verified"] = "true" })
	if got := rig.request(trustedPeer, assertionHdr, tok).Code; got != 200 {
		t.Errorf("email_verified \"true\" = %d, want 200", got)
	}
}

// Unicode case folding must not turn an address nobody wrote into one
// a rule names: the Kelvin sign lower-cases to "k".
func TestEmailsOutsideASCIIAreRefused(t *testing.T) {
	for _, s := range []string{"Kate@example.com", "kate@EXAMPLE.comK",
		"kate@exämple.com", "İvan@example.com", "ka​te@example.com"} {
		if got := cleanEmail(s); got != "" {
			t.Errorf("cleanEmail(%q) = %q, want refused", s, got)
		}
	}
	if got := cleanEmail(" Kate@Example.COM "); got != "kate@example.com" {
		t.Errorf("cleanEmail = %q", got)
	}
	rules := AllowRules{Emails: []string{"Kate@example.com",
		"ok@example.com"}, Domains: []string{"Kexample.com"}}.normalized()
	if len(rules.Emails) != 1 || len(rules.Domains) != 0 {
		t.Errorf("rules = %+v", rules)
	}
	rig := newProxyRig(t, "assertion", func(o *Options, _ *ProxyOptions) {
		o.Auth.Allow = AllowRules{Emails: []string{"kate@example.com"}}
	})
	tok := rig.assertion(func(c map[string]any) {
		c["email"] = "Kate@example.com"
	})
	if got := rig.request(trustedPeer, assertionHdr, tok).Code; got !=
		http.StatusUnauthorized {
		t.Fatalf("a Kelvin-sign address = %d, want 401", got)
	}
}

// A token that lists several audiences must name this client as its
// authorized party.
func TestOIDCNeedsAzpWithSeveralAudiences(t *testing.T) {
	cases := map[string]struct {
		edit func(c map[string]any)
		ok   bool
	}{
		"one audience": {func(c map[string]any) {}, true},
		"two, azp is us": {func(c map[string]any) {
			c["aud"] = []string{fakeClientID, "other-app"}
			c["azp"] = fakeClientID
		}, true},
		"two, no azp": {func(c map[string]any) {
			c["aud"] = []string{fakeClientID, "other-app"}
		}, false},
		"two, azp is another": {func(c map[string]any) {
			c["aud"] = []string{fakeClientID, "other-app"}
			c["azp"] = "other-app"
		}, false},
	}
	for name, tc := range cases {
		rig := newSSORig(t, allowExample, nil)
		rig.idp.claims = tc.edit
		w := rig.signIn("/")
		if got := ssoSession(w) != nil; got != tc.ok {
			t.Errorf("%s: signed in = %v, want %v (%s)", name, got, tc.ok,
				w.Header().Get("Location"))
		}
	}
}

// hostedDomain: Google's hd claim has to be the Workspace domain.
func TestOIDCHostedDomain(t *testing.T) {
	cases := map[string]struct {
		hd string
		ok bool
	}{"matches": {"example.com", true}, "case": {"Example.COM", true},
		"another": {"evil.example.net", false}, "none": {"", false}}
	for name, tc := range cases {
		rig := newSSORig(t, allowExample, func(o *Options) {
			o.Auth.OIDC.HostedDomain = "example.com"
		})
		rig.idp.claims = func(c map[string]any) {
			if tc.hd != "" {
				c["hd"] = tc.hd
			}
		}
		w := rig.signIn("/")
		if got := ssoSession(w) != nil; got != tc.ok {
			t.Errorf("%s: signed in = %v, want %v", name, got, tc.ok)
		}
		if !tc.ok {
			mustContain(t, w.Header().Get("Location"), "sso_denied")
		}
	}
	rig := newSSORig(t, allowExample, nil)
	if ssoSession(rig.signIn("/")) == nil {
		t.Fatal("with no hostedDomain the hd claim must not be needed")
	}
}

// A secure redirect URL marks the cookies Secure whatever the case of
// its scheme (the browser is on https even when kwatch is not told).
func TestRedirectSchemeCaseStillMarksCookiesSecure(t *testing.T) {
	for _, redirect := range []string{fakeRedirect,
		"HTTPS://kwatch.example.com/auth/oidc/callback"} {
		rig := newSSORig(t, allowExample, func(o *Options) {
			o.TrustedProxies = nil
			o.Auth.OIDC.RedirectURL = redirect
		})
		w := rig.do(httptest.NewRequest(http.MethodGet,
			"/auth/oidc/login", nil))
		var flow *http.Cookie
		for _, c := range w.Result().Cookies() {
			if c.Name == flowCookie {
				flow = c
			}
		}
		if flow == nil || !flow.Secure {
			t.Errorf("redirect %q: flow cookie = %+v, want Secure", redirect,
				flow)
		}
	}
}

// dashboard.auth.sessionLifetime ends a single sign-on session sooner
// than the session lifetime, and never the password's.
func TestSSOSessionLifetime(t *testing.T) {
	rig := newSSORig(t, allowExample, func(o *Options) {
		o.Auth.SessionLifetime = 30 * time.Minute
	})
	c := ssoSession(rig.signIn("/"))
	if c == nil || rig.get("/api/me", c).Code != 200 {
		t.Fatal("the new session does not work")
	}
	pw := rig.password("ABCD-EFGH-JKLM-NPQR")
	old := ssoNow
	t.Cleanup(func() { ssoNow = old })
	ssoNow = old.Add(29 * time.Minute)
	if rig.get("/api/me", c).Code != 200 {
		t.Fatal("the session ended early")
	}
	ssoNow = old.Add(31 * time.Minute)
	if got := rig.get("/api/me", c).Code; got != http.StatusUnauthorized {
		t.Fatalf("after 31m = %d, want 401", got)
	}
	if got := rig.get("/api/me", ssoSession(pw)).Code; got != 200 {
		t.Fatalf("the password session ended with it: %d", got)
	}
}

// A secret is the same only when it is the same, whatever its length
// (the comparison is of digests, so its time does not depend on them).
func TestSameSecret(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{{"s3cret", "s3cret", true}, {"s3cret", "s3cret!", false},
		{"s3cret", "", false}, {"", "", true}, {"s3cret", "S3cret", false}} {
		if got := sameSecret(tc.a, tc.b); got != tc.want {
			t.Errorf("sameSecret(%q, %q) = %v", tc.a, tc.b, got)
		}
	}
}
