package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// validateDashboardAuth checks the single sign-on settings.
func validateDashboardAuth(d Dashboard) []error {
	a := d.Auth
	errs := validateSSOLifetime(a.SessionLifetime, d.Lifetime())
	if !a.SSOEnabled() {
		if !a.PasswordEnabled() {
			errs = append(errs, errors.New("dashboard.auth.password."+
				"enabled is false but none of dashboard.auth.oidc, "+
				"github and proxy is enabled: nobody could sign in"))
		}
		return errs
	}
	if len(a.Allow.Emails)+len(a.Allow.Domains)+len(a.Allow.Groups) == 0 {
		errs = append(errs, errors.New("dashboard.auth.allow needs at "+
			"least one of emails, domains or groups when "+
			"dashboard.auth.oidc, github or proxy is enabled: "+
			"with no rule nobody is allowed in"))
	}
	errs = append(errs, validateAllowEntries(a.Allow)...)
	if a.OIDC.Enabled {
		errs = append(errs, validateOIDC(a.OIDC)...)
	}
	if a.GitHub.Enabled {
		errs = append(errs, validateGitHub(a)...)
	}
	if a.Proxy.Enabled {
		errs = append(errs, validateAuthProxy(d)...)
	}
	return errs
}

// validateSSOLifetime checks dashboard.auth.sessionLifetime.
func validateSSOLifetime(raw string, dashboard time.Duration) []error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	life, err := time.ParseDuration(raw)
	if err != nil || life < MinSessionLifetime || life > MaxSessionLifetime {
		return []error{fmt.Errorf("dashboard.auth.sessionLifetime %q "+
			"must be a duration between %s and %s", raw,
			MinSessionLifetime, MaxSessionLifetime)}
	}
	if dashboard == 0 {
		dashboard = DefaultSessionLifetime
	}
	if life > dashboard {
		return []error{fmt.Errorf("dashboard.auth.sessionLifetime %s is "+
			"longer than the dashboard session (%s): it can only "+
			"shorten it, so raise dashboard.sessionLifetime or lower "+
			"this", life, dashboard)}
	}
	return nil
}

func validateAllowEntries(r DashboardAllow) []error {
	var errs []error
	for _, e := range r.Emails {
		if !isASCII(e) {
			errs = append(errs, fmt.Errorf("dashboard.auth.allow.emails "+
				"entry %q has characters outside ASCII: kwatch refuses "+
				"such addresses at sign-in, so it could never match",
				e))
		}
		local, domain, _ := strings.Cut(e, "@")
		if strings.Count(e, "@") != 1 || strings.ContainsAny(e, " \t") ||
			local == "" || domain == "" {
			errs = append(errs, fmt.Errorf("dashboard.auth.allow.emails "+
				"entry %q is not an email address; for a whole domain "+
				"use dashboard.auth.allow.domains", e))
		}
	}
	for _, d := range r.Domains {
		if !isASCII(d) {
			errs = append(errs, fmt.Errorf("dashboard.auth.allow.domains "+
				"entry %q has characters outside ASCII: write an "+
				"international domain in punycode (xn--)", d))
		}
		if d = strings.TrimPrefix(strings.TrimSpace(d), "@"); d == "" ||
			strings.ContainsAny(d, "@ \t/") {
			errs = append(errs, fmt.Errorf("dashboard.auth.allow.domains "+
				"entry %q is not a domain", d))
		}
	}
	for _, g := range r.Groups {
		if strings.TrimSpace(g) == "" {
			errs = append(errs, errors.New(
				"dashboard.auth.allow.groups has an empty entry"))
		}
	}
	return errs
}

// secureURL checks name is an absolute https URL; plain http is
// accepted for a loopback host only (a local provider, a test).
func secureURL(name, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return fmt.Errorf("%s %q is not an absolute URL", name, raw)
	}
	if u.Scheme == "https" {
		return nil
	}
	ip, perr := netip.ParseAddr(u.Hostname())
	if u.Scheme == "http" && (u.Hostname() == "localhost" ||
		perr == nil && ip.IsLoopback()) {
		return nil
	}
	return fmt.Errorf("%s %q must be an https URL", name, raw)
}

// CallbackPath is where kwatch serves the OIDC redirect.
const CallbackPath = "/auth/oidc/callback"

func validateOIDC(o DashboardOIDCAuth) []error {
	var errs []error
	if strings.TrimSpace(o.ClientID) == "" {
		errs = append(errs, errors.New(
			"dashboard.auth.oidc.clientID is required"))
	}
	if err := secureURL("dashboard.auth.oidc.issuer", o.Issuer); err != nil {
		errs = append(errs, err)
	}
	err := secureURL("dashboard.auth.oidc.redirectURL", o.RedirectURL)
	if err != nil {
		errs = append(errs, err)
	} else if u, _ := url.Parse(o.RedirectURL); u.Path != CallbackPath ||
		u.RawQuery != "" || u.Fragment != "" {
		errs = append(errs, fmt.Errorf("dashboard.auth.oidc.redirectURL "+
			"must end in %s with no query", CallbackPath))
	}
	if h := o.HostedDomain; h != "" && (!isASCII(h) ||
		strings.ContainsAny(h, "@ \t/")) {
		errs = append(errs, fmt.Errorf("dashboard.auth.oidc.hostedDomain "+
			"%q is not a domain", h))
	}
	if len(o.Name) > 40 || strings.ContainsFunc(o.Name, controlRune) {
		errs = append(errs, errors.New("dashboard.auth.oidc.name must be "+
			"plain text of at most 40 characters"))
	}
	return errs
}

func validateAuthProxy(d Dashboard) []error {
	p := d.Auth.Proxy
	var errs []error
	if len(d.TrustedProxies) == 0 {
		errs = append(errs, errors.New("dashboard.auth.proxy needs "+
			"dashboard.trustedProxies: its headers are believed only "+
			"from those peers"))
	}
	if strings.TrimSpace(p.Header) == "" {
		errs = append(errs, errors.New(
			"dashboard.auth.proxy.header is required"))
	}
	if (p.SecretHeader == "") != (p.Secret == "") {
		errs = append(errs, errors.New("dashboard.auth.proxy."+
			"secretHeader and dashboard.auth.proxy.secret go together"))
	}
	switch p.Mode {
	case ProxyModeHeader:
		errs = append(errs, validateHeaderPeers(d.TrustedProxies)...)
	case ProxyModeAssertion:
		errs = append(errs, validateAssertion(p)...)
	case "":
		errs = append(errs, fmt.Errorf("dashboard.auth.proxy.mode is "+
			"required: %q (signed JWT, preferred) or %q",
			ProxyModeAssertion, ProxyModeHeader))
	default:
		errs = append(errs, fmt.Errorf("dashboard.auth.proxy.mode %q "+
			"must be %q or %q", p.Mode, ProxyModeAssertion,
			ProxyModeHeader))
	}
	return errs
}

func validateAssertion(p DashboardProxyAuth) []error {
	var errs []error
	if (p.JWKSURL == "") == (p.KeyURL == "") {
		return []error{errors.New("dashboard.auth.proxy needs exactly " +
			"one of jwksURL or keyURL in assertion mode")}
	}
	if p.JWKSURL != "" {
		if err := secureURL("dashboard.auth.proxy.jwksURL",
			p.JWKSURL); err != nil {
			errs = append(errs, err)
		}
		if p.Audience == "" {
			errs = append(errs, errors.New("dashboard.auth.proxy."+
				"audience is required with jwksURL: without it a "+
				"token made for another application would pass"))
		}
		return errs
	}
	if err := secureURL("dashboard.auth.proxy.keyURL",
		strings.ReplaceAll(p.KeyURL, "{kid}", "k")); err != nil {
		errs = append(errs, err)
	}
	if p.Audience == "" {
		errs = append(errs, errors.New("dashboard.auth.proxy.audience "+
			"(the OIDC client ID) is required with keyURL: the signer "+
			"alone cannot tell apart the authenticate rules of one "+
			"load balancer, and nor can the issuer when they share a "+
			"provider"))
	}
	if !strings.Contains(p.KeyURL, "{kid}") || p.Signer == "" {
		errs = append(errs, errors.New("dashboard.auth.proxy.keyURL "+
			"needs {kid} in it and dashboard.auth.proxy.signer (the "+
			"load balancer ARN)"))
	}
	return errs
}

// validateHeaderPeers requires, for header mode, that every trusted
// proxy is one address. A plain header is believed on the peer's word
// alone, so a range would let any pod in it name any user; a signed
// assertion does not need this.
func validateHeaderPeers(trusted []string) []error {
	var errs []error
	for _, entry := range trusted {
		entry = strings.TrimSpace(entry)
		p, err := netip.ParsePrefix(entry)
		if err != nil || p.Bits() == p.Addr().BitLen() {
			continue
		}
		errs = append(errs, fmt.Errorf("dashboard.auth.proxy.mode "+
			"header needs every dashboard.trustedProxies entry to be a "+
			"single address (/32 or /128), but %q is a range: a plain "+
			"header is believed from the peer alone, so any pod in the "+
			"range could name any user; list the proxy's address or use "+
			"a signed assertion", entry))
	}
	return errs
}
