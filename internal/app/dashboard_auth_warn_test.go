package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/config"
)

func TestEntraWithEmailRulesOnlyIsFlagged(t *testing.T) {
	auth := func(issuer string, allow config.DashboardAllow) config.DashboardAuth {
		return config.DashboardAuth{Allow: allow,
			OIDC: config.DashboardOIDCAuth{Enabled: true, Issuer: issuer}}
	}
	entra := "https://login.microsoftonline.com/tenant/v2.0"
	emails := config.DashboardAllow{Emails: []string{"a@example.com"}}
	assert.True(t, entraEmailOnly(auth(entra, emails)))
	assert.False(t, entraEmailOnly(auth(entra, config.DashboardAllow{
		Emails: emails.Emails, Domains: []string{"example.com"}})))
	assert.False(t, entraEmailOnly(auth(entra, config.DashboardAllow{
		Emails: emails.Emails, Groups: []string{"sre"}})))
	assert.False(t, entraEmailOnly(auth("https://idp.example.com", emails)))
	off := auth(entra, emails)
	off.OIDC.Enabled = false
	assert.False(t, entraEmailOnly(off))
}
