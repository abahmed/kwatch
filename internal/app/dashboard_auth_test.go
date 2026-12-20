package app

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/feature"
)

func oidcDashboard() config.Dashboard {
	return config.Dashboard{Enabled: true, Auth: config.DashboardAuth{
		Allow: config.DashboardAllow{Domains: []string{"example.com"}},
		OIDC: config.DashboardOIDCAuth{Enabled: true,
			Issuer: "https://idp.example.com", ClientID: "kwatch",
			ClientSecret: "s", RedirectURL: "https://k.example.com/x"}}}
}

// Single sign-on is Pro: the Community edition refuses it, so the
// dashboard is not served behind a sign-in the operator thinks is there.
func TestCommunityRefusesSingleSignOn(t *testing.T) {
	_, err := dashboardAuth(oidcDashboard(), feature.CommunityEntitlements())
	if err == nil {
		t.Fatal("the Community edition accepted dashboard.auth.oidc")
	}
	if _, err := dashboardAuth(oidcDashboard(), nil); err == nil {
		t.Fatal("no entitlements accepted dashboard.auth.oidc")
	}
}

func TestProEditionGetsSingleSignOnOptions(t *testing.T) {
	got, err := dashboardAuth(oidcDashboard(), feature.ProEntitlements())
	if err != nil || got.OIDC == nil || got.OIDC.ClientSecret != "s" ||
		got.Allow.Domains[0] != "example.com" || got.NoPassword {
		t.Fatalf("options = %+v, err = %v", got, err)
	}
	off := false
	d := oidcDashboard()
	d.Auth.Password.Enabled = &off
	if got, _ := dashboardAuth(d, feature.ProEntitlements()); !got.NoPassword {
		t.Fatal("password.enabled=false was lost")
	}
}

// Without single sign-on configured, any edition gets the old
// behaviour.
func TestNoSingleSignOnChangesNothing(t *testing.T) {
	got, err := dashboardAuth(config.Dashboard{Enabled: true},
		feature.CommunityEntitlements())
	if err != nil || got.OIDC != nil || got.Proxy != nil || got.NoPassword {
		t.Fatalf("options = %+v, err = %v", got, err)
	}
}

// The hardening settings reach the dashboard: the proxy's shared
// secret, Google's hosted domain and the single sign-on lifetime.
func TestHardeningSettingsReachTheDashboard(t *testing.T) {
	d := oidcDashboard()
	d.Auth.OIDC.HostedDomain = "example.com"
	d.Auth.SessionLifetime = "2h"
	d.TrustedProxies = []string{"10.1.2.3"}
	d.Auth.Proxy = config.DashboardProxyAuth{Enabled: true,
		Mode: config.ProxyModeHeader, Header: "X-Auth-Request-Email",
		SecretHeader: "X-Kwatch-Secret", Secret: "shh"}
	got, err := dashboardAuth(d, feature.ProEntitlements())
	if err != nil {
		t.Fatal(err)
	}
	if got.OIDC.HostedDomain != "example.com" ||
		got.SessionLifetime != 2*time.Hour ||
		got.Proxy.SecretHeader != "X-Kwatch-Secret" ||
		got.Proxy.Secret != "shh" {
		t.Fatalf("options = %+v / %+v", got.OIDC, got.Proxy)
	}
}
