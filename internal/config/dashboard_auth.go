package config

import (
	"os"
	"strings"
	"time"
)

// DashboardAuth configures who may sign in to the dashboard besides the
// shared password and the API bearer token. Read-only; everything here
// is off by default, and with none of it set the password and token
// behave as before.
type DashboardAuth struct {
	// Password is the shared sign-in password (break-glass once single
	// sign-on works).
	Password DashboardPasswordAuth `yaml:"password"`
	// Proxy accepts the user a trusted authenticating proxy names.
	Proxy DashboardProxyAuth `yaml:"proxy"`
	// OIDC signs people in with an OpenID Connect provider.
	OIDC DashboardOIDCAuth `yaml:"oidc"`
	// GitHub signs people in with a GitHub App of the operator's.
	GitHub DashboardGitHubAuth `yaml:"github"`
	// Allow says which signed-in people may see the dashboard. At least
	// one entry is required when any of them is on; with none nobody
	// is let in.
	Allow DashboardAllow `yaml:"allow"`
	// SessionLifetime ends a single sign-on session sooner than
	// dashboard.sessionLifetime: a Go duration between 15m and 168h.
	// Empty keeps dashboard.sessionLifetime. A person disabled at the
	// provider keeps access until their session ends, so a short value
	// bounds that.
	SessionLifetime string `yaml:"sessionLifetime"`
}

// DashboardPasswordAuth switches the shared password sign-in.
type DashboardPasswordAuth struct {
	// Enabled turns the password sign-in on or off. Empty means on.
	// It can be false only when oidc, github or proxy is enabled, so the
	// dashboard is never left without a way in.
	Enabled *bool `yaml:"enabled"`
}

// DashboardAllow is the authorization rule set shared by proxy and
// OIDC sign-ins. A person is allowed when any rule matches.
type DashboardAllow struct {
	// Emails are exact addresses (case-insensitive).
	Emails []string `yaml:"emails"`
	// Domains are email domains (case-insensitive, exact: example.com
	// does not match mail.example.com).
	Domains []string `yaml:"domains"`
	// Groups are group names or IDs as the provider sends them (case
	// sensitive).
	Groups []string `yaml:"groups"`
}

// DashboardOIDCAuth is native OpenID Connect sign-in with Authorization
// Code and PKCE.
type DashboardOIDCAuth struct {
	Enabled bool `yaml:"enabled"`
	// Name is shown on the button: "Sign in with <name>". Default
	// "SSO".
	Name string `yaml:"name"`
	// Issuer is the provider's issuer URL; discovery reads
	// <issuer>/.well-known/openid-configuration. https only.
	Issuer   string `yaml:"issuer"`
	ClientID string `yaml:"clientID"`
	// ClientSecret must be a ${file:/path} reference;
	// KWATCH_DASHBOARD_OIDC_CLIENT_SECRET overrides it. Empty is for a
	// public client that uses PKCE alone.
	ClientSecret string `yaml:"clientSecret"`
	// RedirectURL is the address people reach kwatch at plus
	// /auth/oidc/callback; register it with the provider.
	RedirectURL string `yaml:"redirectURL"`
	// Scopes default to openid, email and profile.
	Scopes []string `yaml:"scopes"`
	// EmailClaim, NameClaim and GroupsClaim name the ID token claims
	// read. Defaults: email, name, groups.
	EmailClaim  string `yaml:"emailClaim"`
	NameClaim   string `yaml:"nameClaim"`
	GroupsClaim string `yaml:"groupsClaim"`
	// HostedDomain, for Google, is the Workspace domain the ID token's
	// hd claim must name: a consumer account with an address of the
	// domain has no hd and is refused. Empty checks nothing.
	HostedDomain string `yaml:"hostedDomain"`
}

// DashboardGitHubAuth signs people in with GitHub. The groups of the
// allow rules are then organizations ("acme") and teams
// ("acme/platform", by the team's slug).
type DashboardGitHubAuth struct {
	Enabled bool `yaml:"enabled"`
	// URL is the GitHub server; empty is https://github.com.
	URL      string `yaml:"url"`
	ClientID string `yaml:"clientID"`
	// ClientSecret must be a ${file:/path} reference;
	// KWATCH_DASHBOARD_GITHUB_CLIENT_SECRET overrides it.
	ClientSecret string `yaml:"clientSecret"`
	// RedirectURL is the address people reach kwatch at plus
	// /auth/github/callback; it is the app's callback URL.
	RedirectURL string `yaml:"redirectURL"`
}

// Proxy modes of dashboard.auth.proxy.mode.
const (
	ProxyModeAssertion = "assertion"
	ProxyModeHeader    = "header"
)

// DashboardProxyAuth reads the user from an authenticating proxy in
// front of kwatch. It counts only for requests from
// dashboard.trustedProxies, which must be set.
type DashboardProxyAuth struct {
	Enabled bool `yaml:"enabled"`
	// Mode is "assertion" (a signed JWT the proxy adds; preferred) or
	// "header" (a plain header the proxy sets).
	Mode string `yaml:"mode"`
	// Header carries the assertion, or in header mode the email.
	Header string `yaml:"header"`
	// JWKSURL is where the assertion's keys are published (Cloudflare
	// Access, Google IAP). KeyURL is for a provider that publishes one
	// public key per key ID, with {kid} in it (AWS ALB). Exactly one in
	// assertion mode.
	JWKSURL string `yaml:"jwksURL"`
	KeyURL  string `yaml:"keyURL"`
	// Issuer is checked when set. Audience is required in assertion
	// mode (with KeyURL it is the OIDC client ID); with KeyURL, Signer
	// (the load balancer ARN) is required too.
	Issuer   string `yaml:"issuer"`
	Audience string `yaml:"audience"`
	Signer   string `yaml:"signer"`
	// EmailClaim, NameClaim and GroupsClaim name the assertion claims
	// read. Defaults: email, name, groups.
	EmailClaim  string `yaml:"emailClaim"`
	NameClaim   string `yaml:"nameClaim"`
	GroupsClaim string `yaml:"groupsClaim"`
	// NameHeader and GroupsHeader are optional plain headers (header
	// mode); groups are comma separated.
	NameHeader   string `yaml:"nameHeader"`
	GroupsHeader string `yaml:"groupsHeader"`
	// SecretHeader names a header the proxy adds with Secret in it;
	// without it (or with another value) the request names nobody. Set
	// both or neither. Secret must be a ${file:/path} reference;
	// KWATCH_DASHBOARD_PROXY_SECRET overrides it.
	SecretHeader string `yaml:"secretHeader"`
	Secret       string `yaml:"secret"`
}

const (
	dashboardOIDCSecretEnv   = "KWATCH_DASHBOARD_OIDC_CLIENT_SECRET"
	dashboardProxySecretEnv  = "KWATCH_DASHBOARD_PROXY_SECRET"
	dashboardGitHubSecretEnv = "KWATCH_DASHBOARD_GITHUB_CLIENT_SECRET"
)

// applyDashboardAuthEnv lets the chart hand the client secret and the
// proxy's shared secret over as environment variables from a Secret.
func applyDashboardAuthEnv(c *Config) {
	if v := strings.TrimSpace(os.Getenv(dashboardOIDCSecretEnv)); v != "" {
		c.Dashboard.Auth.OIDC.ClientSecret = v
	}
	if v := strings.TrimSpace(os.Getenv(
		dashboardGitHubSecretEnv)); v != "" {
		c.Dashboard.Auth.GitHub.ClientSecret = v
	}
	if v := strings.TrimSpace(os.Getenv(dashboardProxySecretEnv)); v != "" {
		c.Dashboard.Auth.Proxy.Secret = v
	}
}

// Lifetime is how long a single sign-on session lasts at most, or 0 to
// keep dashboard.sessionLifetime (also when the value is not valid:
// validation reports that).
func (a DashboardAuth) Lifetime() time.Duration {
	life, err := parseSessionLifetime(a.SessionLifetime)
	if err != nil {
		return 0
	}
	return life
}

// PasswordEnabled reports whether the shared password sign-in is on.
func (a DashboardAuth) PasswordEnabled() bool {
	return a.Password.Enabled == nil || *a.Password.Enabled
}

// SSOEnabled reports whether some single sign-on is on.
func (a DashboardAuth) SSOEnabled() bool {
	return a.Proxy.Enabled || a.OIDC.Enabled || a.GitHub.Enabled
}
