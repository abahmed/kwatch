package app

import (
	"errors"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/feature"
)

// dashboardAuth turns dashboard.auth into the dashboard's options.
// Single sign-on is Pro: a Community install that configures it is
// refused here, so the dashboard is not served with a sign-in the
// operator believes is in place.
func dashboardAuth(
	dc config.Dashboard, e feature.Entitlements,
) (dashboard.AuthOptions, error) {
	a := dc.Auth
	if !a.SSOEnabled() {
		return dashboard.AuthOptions{NoPassword: !a.PasswordEnabled()}, nil
	}
	if !feature.OrCommunity(e).Has(feature.DashboardSSO) {
		return dashboard.AuthOptions{}, errors.New("dashboard.auth.oidc, " +
			"github and proxy need the Pro edition")
	}
	warnEntraEmailOnly(a)
	out := dashboard.AuthOptions{
		NoPassword: !a.PasswordEnabled(),
		Allow: dashboard.AllowRules{Emails: a.Allow.Emails,
			Domains: a.Allow.Domains, Groups: a.Allow.Groups},
		SessionLifetime: a.Lifetime(),
	}
	if p := a.Proxy; p.Enabled {
		out.Proxy = &dashboard.ProxyOptions{Mode: p.Mode, Header: p.Header,
			JWKSURL: p.JWKSURL, KeyURL: p.KeyURL, Issuer: p.Issuer,
			Audience: p.Audience, Signer: p.Signer,
			EmailClaim: p.EmailClaim, NameClaim: p.NameClaim,
			GroupsClaim: p.GroupsClaim, NameHeader: p.NameHeader,
			GroupsHeader: p.GroupsHeader,
			SecretHeader: p.SecretHeader, Secret: p.Secret}
	}
	if o := a.OIDC; o.Enabled {
		out.OIDC = &dashboard.OIDCOptions{Name: o.Name, Issuer: o.Issuer,
			ClientID: o.ClientID, ClientSecret: o.ClientSecret,
			RedirectURL: o.RedirectURL, Scopes: o.Scopes,
			EmailClaim: o.EmailClaim, NameClaim: o.NameClaim,
			GroupsClaim: o.GroupsClaim, HostedDomain: o.HostedDomain}
	}
	if g := a.GitHub; g.Enabled {
		out.GitHub = &dashboard.GitHubOptions{URL: g.URL,
			ClientID: g.ClientID, ClientSecret: g.ClientSecret,
			RedirectURL: g.RedirectURL}
	}
	return out, nil
}
