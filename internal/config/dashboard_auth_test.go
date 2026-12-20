package config

import (
	"os"
	"testing"
)

// ssoConfig is a valid OIDC setup; tests spoil one thing.
func ssoConfig() *Config {
	cfg := DefaultConfig()
	cfg.Dashboard.Enabled = true
	cfg.Dashboard.Auth = DashboardAuth{
		Allow: DashboardAllow{Domains: []string{"example.com"}},
		OIDC: DashboardOIDCAuth{Enabled: true,
			Issuer: "https://idp.example.com", ClientID: "kwatch",
			RedirectURL: "https://kwatch.example.com/auth/oidc/callback"},
	}
	return cfg
}

func proxyConfig(mode string) *Config {
	cfg := DefaultConfig()
	cfg.Dashboard.Enabled = true
	cfg.Dashboard.TrustedProxies = []string{"10.1.2.3"}
	cfg.Dashboard.Auth = DashboardAuth{
		Allow: DashboardAllow{Emails: []string{"a@example.com"}},
		Proxy: DashboardProxyAuth{Enabled: true, Mode: mode,
			Header: "Cf-Access-Jwt-Assertion"},
	}
	return cfg
}

func TestDashboardAuthDefaultsChangeNothing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Dashboard.Enabled = true
	if errs := Validate(cfg); len(errs) != 0 {
		t.Fatalf("defaults rejected: %v", errs)
	}
	a := cfg.Dashboard.Auth
	if !a.PasswordEnabled() || a.SSOEnabled() {
		t.Fatalf("password on = %v, sso on = %v", a.PasswordEnabled(),
			a.SSOEnabled())
	}
}

func TestValidOIDCAndProxySetupsPass(t *testing.T) {
	cfg := proxyConfig(ProxyModeAssertion)
	cfg.Dashboard.Auth.Proxy.JWKSURL = "https://t.example.com/certs"
	cfg.Dashboard.Auth.Proxy.Audience = "aud"
	for name, c := range map[string]*Config{"oidc": ssoConfig(),
		"proxy assertion": cfg, "proxy header": proxyConfig(ProxyModeHeader)} {
		if errs := Validate(c); len(errs) != 0 {
			t.Errorf("%s rejected: %v", name, errs)
		}
	}
}

// With no allow rule nobody could sign in, so kwatch does not start.
func TestSSOWithNoAllowRuleFailsStartup(t *testing.T) {
	for name, cfg := range map[string]*Config{"oidc": ssoConfig(),
		"proxy": proxyConfig(ProxyModeHeader)} {
		cfg.Dashboard.Auth.Allow = DashboardAllow{}
		assertErrorContains(t, Validate(cfg),
			"dashboard.auth.allow needs at least one of emails, "+
				"domains or groups")
		_ = name
	}
}

func TestPasswordOffNeedsAWayIn(t *testing.T) {
	off := false
	cfg := DefaultConfig()
	cfg.Dashboard.Enabled = true
	cfg.Dashboard.Auth.Password.Enabled = &off
	assertErrorContains(t, Validate(cfg), "nobody could sign in")

	cfg = ssoConfig()
	cfg.Dashboard.Auth.Password.Enabled = &off
	if errs := Validate(cfg); len(errs) != 0 {
		t.Fatalf("password off beside OIDC rejected: %v", errs)
	}
}

func TestProxySignInNeedsTrustedProxies(t *testing.T) {
	cfg := proxyConfig(ProxyModeHeader)
	cfg.Dashboard.TrustedProxies = nil
	assertErrorContains(t, Validate(cfg),
		"dashboard.auth.proxy needs dashboard.trustedProxies")
}

func TestAssertionModeNeedsKeysAndAnAudience(t *testing.T) {
	cfg := proxyConfig(ProxyModeAssertion)
	assertErrorContains(t, Validate(cfg), "exactly one of jwksURL or keyURL")

	cfg.Dashboard.Auth.Proxy.JWKSURL = "https://t.example.com/certs"
	assertErrorContains(t, Validate(cfg), "audience is required")

	cfg = proxyConfig(ProxyModeAssertion)
	cfg.Dashboard.Auth.Proxy.KeyURL = "https://keys.example.com/{kid}"
	assertErrorContains(t, Validate(cfg), "signer")

	cfg = proxyConfig("bogus")
	assertErrorContains(t, Validate(cfg), "dashboard.auth.proxy.mode")
}

func TestOIDCURLsAreChecked(t *testing.T) {
	cfg := ssoConfig()
	cfg.Dashboard.Auth.OIDC.Issuer = "http://idp.example.com"
	assertErrorContains(t, Validate(cfg), "must be an https URL")

	cfg = ssoConfig()
	cfg.Dashboard.Auth.OIDC.Issuer = "http://127.0.0.1:5556/dex"
	if errs := Validate(cfg); len(errs) != 0 {
		t.Fatalf("a loopback provider rejected: %v", errs)
	}

	cfg = ssoConfig()
	cfg.Dashboard.Auth.OIDC.RedirectURL = "https://kwatch.example.com/cb"
	assertErrorContains(t, Validate(cfg), "/auth/oidc/callback")

	cfg = ssoConfig()
	cfg.Dashboard.Auth.OIDC.ClientID = ""
	assertErrorContains(t, Validate(cfg), "clientID is required")
}

func TestAllowEntriesAreChecked(t *testing.T) {
	cfg := ssoConfig()
	cfg.Dashboard.Auth.Allow = DashboardAllow{
		Emails: []string{"not-an-email"}, Domains: []string{"a@b"}}
	errs := Validate(cfg)
	assertErrorContains(t, errs, "is not an email address")
	assertErrorContains(t, errs, "is not a domain")
}

func TestClientSecretMustBeAFileReference(t *testing.T) {
	err := validateSecretReferences("dashboard:\n  auth:\n    oidc:\n" +
		"      clientSecret: hunter2\n")
	if err == nil {
		t.Fatal("a literal client secret was accepted")
	}
	if err := validateSecretReferences("dashboard:\n  auth:\n    oidc:\n" +
		"      clientSecret: ${file:/etc/kwatch/oidc/client-secret}\n"); err != nil {
		t.Fatalf("a file reference was refused: %v", err)
	}
}

func TestClientSecretComesFromTheEnvironmentOrAFile(t *testing.T) {
	t.Setenv(dashboardOIDCSecretEnv, "from-env")
	cfg := loadConfigText(t, "dashboard:\n  enabled: true\n")
	if got := cfg.Dashboard.Auth.OIDC.ClientSecret; got != "from-env" {
		t.Fatalf("client secret = %q", got)
	}
	t.Setenv(dashboardOIDCSecretEnv, "")
	secret := t.TempDir() + "/client-secret"
	if err := os.WriteFile(secret, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg = loadConfigText(t, "dashboard:\n  auth:\n    oidc:\n"+
		"      clientSecret: ${file:"+secret+"}\n")
	if got := cfg.Dashboard.Auth.OIDC.ClientSecret; got != "from-file" {
		t.Fatalf("client secret = %q", got)
	}
}

// A KwatchConfig object cannot switch sign-in methods on: the key is
// not on the overlay allowlist.
func TestDashboardAuthIsAKnownKey(t *testing.T) {
	if !KnownKey("dashboard", "auth", "oidc", "clientSecret") {
		t.Fatal("dashboard.auth.oidc.clientSecret is not a known key")
	}
}
