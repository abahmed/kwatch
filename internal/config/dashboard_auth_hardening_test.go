package config

import "testing"

// Header mode believes a plain header from the peer alone, so a range
// of trusted peers is a configuration error there.
func TestHeaderModeNeedsSingleAddressPeers(t *testing.T) {
	for _, peers := range [][]string{{"10.0.0.0/8"},
		{"10.1.2.3", "10.1.2.0/24"}, {"2001:db8::/48"}} {
		cfg := proxyConfig(ProxyModeHeader)
		cfg.Dashboard.TrustedProxies = peers
		assertErrorContains(t, Validate(cfg), "single address (/32 or /128)")
	}
	for _, peers := range [][]string{{"10.1.2.3"}, {"10.1.2.3/32"},
		{"2001:db8::1/128", "10.1.2.4"}} {
		cfg := proxyConfig(ProxyModeHeader)
		cfg.Dashboard.TrustedProxies = peers
		if errs := Validate(cfg); len(errs) != 0 {
			t.Errorf("%v rejected: %v", peers, errs)
		}
	}
	cfg := proxyConfig(ProxyModeAssertion)
	cfg.Dashboard.TrustedProxies = []string{"10.0.0.0/8"}
	cfg.Dashboard.Auth.Proxy.JWKSURL = "https://t.example.com/certs"
	cfg.Dashboard.Auth.Proxy.Audience = "aud"
	if errs := Validate(cfg); len(errs) != 0 {
		t.Fatalf("assertion mode with a range rejected: %v", errs)
	}
}

func TestProxySecretNeedsItsHeader(t *testing.T) {
	cfg := proxyConfig(ProxyModeHeader)
	cfg.Dashboard.TrustedProxies = []string{"10.1.2.3"}
	cfg.Dashboard.Auth.Proxy.SecretHeader = "X-Kwatch-Secret"
	assertErrorContains(t, Validate(cfg), "go together")
	cfg.Dashboard.Auth.Proxy.Secret = "${file:/etc/kwatch/proxy/secret}"
	if errs := Validate(cfg); len(errs) != 0 {
		t.Fatalf("both set, rejected: %v", errs)
	}
}

func TestProxySecretMustBeAFileReference(t *testing.T) {
	if err := validateSecretReferences("dashboard:\n  auth:\n    proxy:\n" +
		"      secret: hunter2\n"); err == nil {
		t.Fatal("a literal proxy secret was accepted")
	}
	if err := validateSecretReferences("dashboard:\n  auth:\n    proxy:\n" +
		"      secret: ${file:/etc/kwatch/proxy/secret}\n"); err != nil {
		t.Fatalf("a file reference was refused: %v", err)
	}
	t.Setenv(dashboardProxySecretEnv, "from-env")
	cfg := loadConfigText(t, "dashboard:\n  enabled: true\n")
	if got := cfg.Dashboard.Auth.Proxy.Secret; got != "from-env" {
		t.Fatalf("secret = %q, want the environment's", got)
	}
}

// The ALB signer alone cannot tell the rules of one load balancer
// apart, and nor can the issuer when they share a provider: the client
// ID (audience) is required with keyURL.
func TestALBKeyURLNeedsAnAudience(t *testing.T) {
	cfg := proxyConfig(ProxyModeAssertion)
	cfg.Dashboard.Auth.Proxy.KeyURL = "https://keys.example.com/{kid}"
	cfg.Dashboard.Auth.Proxy.Signer = "arn:aws:elasticloadbalancing:x"
	assertErrorContains(t, Validate(cfg), "audience")
	cfg.Dashboard.Auth.Proxy.Issuer = "https://idp.example.com"
	assertErrorContains(t, Validate(cfg), "audience")
	cfg.Dashboard.Auth.Proxy.Audience = "client-id"
	if errs := Validate(cfg); len(errs) != 0 {
		t.Fatalf("with an audience, rejected: %v", errs)
	}
}

// An allow entry outside ASCII could never match (such addresses are
// refused at sign-in), so it is reported instead of sitting there.
func TestAllowEntriesOutsideASCIIAreRefused(t *testing.T) {
	cfg := ssoConfig()
	cfg.Dashboard.Auth.Allow = DashboardAllow{
		Emails:  []string{"Kate@example.com"},
		Domains: []string{"bücher.example"}}
	errs := Validate(cfg)
	assertErrorContains(t, errs, "allow.emails entry")
	assertErrorContains(t, errs, "punycode")
}

func TestSSOSessionLifetimeAndHostedDomainAreChecked(t *testing.T) {
	for _, bad := range []string{"1m", "200h", "soon"} {
		cfg := ssoConfig()
		cfg.Dashboard.Auth.SessionLifetime = bad
		assertErrorContains(t, Validate(cfg),
			"dashboard.auth.sessionLifetime")
	}
	cfg := ssoConfig()
	cfg.Dashboard.Auth.SessionLifetime = "2h"
	cfg.Dashboard.Auth.OIDC.HostedDomain = "example.com"
	if errs := Validate(cfg); len(errs) != 0 {
		t.Fatalf("valid values rejected: %v", errs)
	}
	if got := cfg.Dashboard.Auth.Lifetime().Hours(); got != 2 {
		t.Fatalf("Lifetime = %vh, want 2h", got)
	}
	cfg.Dashboard.Auth.OIDC.HostedDomain = "a@b"
	assertErrorContains(t, Validate(cfg), "hostedDomain")
}
