package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func githubDashboard() Dashboard {
	var d Dashboard
	d.Auth.Allow.Groups = []string{"acme", "acme/platform"}
	d.Auth.GitHub = DashboardGitHubAuth{Enabled: true, ClientID: "app",
		ClientSecret: "from-a-file",
		RedirectURL:  "https://kwatch.example.com/auth/github/callback"}
	return d
}

func TestGitHubSignInSettings(t *testing.T) {
	require.Empty(t, validateDashboardAuth(githubDashboard()))
	for want, breakIt := range map[string]func(*DashboardAuth){
		"both enabled": func(a *DashboardAuth) {
			a.OIDC = DashboardOIDCAuth{Enabled: true, ClientID: "x",
				Issuer:      "https://idp.example.com",
				RedirectURL: "https://k.example.com" + CallbackPath}
		},
		"clientSecret": func(a *DashboardAuth) {
			a.GitHub.ClientSecret = ""
		},
		"must end in": func(a *DashboardAuth) {
			a.GitHub.RedirectURL = "https://k.example.com" + CallbackPath
		},
		"must be an https URL": func(a *DashboardAuth) {
			a.GitHub.URL = "http://github.example.com"
		},
		"address alone": func(a *DashboardAuth) {
			a.GitHub.URL = "https://github.example.com/api/v3"
		},
		"not a GitHub organization": func(a *DashboardAuth) {
			a.Allow.Groups = []string{"acme/platform/x"}
		},
	} {
		d := githubDashboard()
		breakIt(&d.Auth)
		errs := errorTexts(validateDashboardAuth(d))
		require.Len(t, errs, 1, want)
		assert.Contains(t, errs[0], want)
	}
}

func TestGitHubSecretStaysInAFile(t *testing.T) {
	err := validateSecretReferences("dashboard:\n  auth:\n    github:\n" +
		"      clientSecret: in-plain-text\n")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "dashboard.auth.github.clientSecret")
}
