package app

import (
	"net/url"
	"strings"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/config"
)

// entraHost is the sign-in host of Microsoft Entra ID.
const entraHost = "login.microsoftonline.com"

// entraEmailOnly reports an OIDC sign-in through Microsoft Entra whose
// allow rules are email addresses only. Entra does not send
// email_verified, so the address is trusted as the token states it; a
// domain or group rule narrows who may sign in.
func entraEmailOnly(a config.DashboardAuth) bool {
	if !a.OIDC.Enabled {
		return false
	}
	u, err := url.Parse(a.OIDC.Issuer)
	if err != nil || !strings.EqualFold(u.Hostname(), entraHost) {
		return false
	}
	return len(a.Allow.Emails) > 0 && len(a.Allow.Domains) == 0 &&
		len(a.Allow.Groups) == 0
}

// warnEntraEmailOnly says so at startup.
func warnEntraEmailOnly(a config.DashboardAuth) {
	if entraEmailOnly(a) {
		klog.Warning("dashboard.auth: Microsoft Entra omits " +
			"email_verified, so allow.emails alone trusts an " +
			"unverified address; add allow.domains or allow.groups")
	}
}
