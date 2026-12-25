package config

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// GitHubCallbackPath is where kwatch serves the GitHub redirect.
const GitHubCallbackPath = "/auth/github/callback"

// githubGroup is an organization, or one of its teams by slug.
var githubGroup = regexp.MustCompile(
	`^[A-Za-z0-9][A-Za-z0-9_-]*(/[A-Za-z0-9_][A-Za-z0-9_.-]*)?$`)

func validateGitHub(a DashboardAuth) []error {
	g := a.GitHub
	var errs []error
	if a.OIDC.Enabled {
		errs = append(errs, errors.New("dashboard.auth.oidc and "+
			"dashboard.auth.github are both enabled: the sign-in page "+
			"has one provider, so turn one off"))
	}
	if strings.TrimSpace(g.ClientID) == "" ||
		strings.TrimSpace(g.ClientSecret) == "" {
		errs = append(errs, errors.New("dashboard.auth.github needs the "+
			"app's clientID and clientSecret"))
	}
	if g.URL != "" {
		errs = append(errs, validateGitHubURL(g.URL)...)
	}
	const name = "dashboard.auth.github.redirectURL"
	if err := secureURL(name, g.RedirectURL); err != nil {
		errs = append(errs, err)
	} else if u, _ := url.Parse(g.RedirectURL); u.Path !=
		GitHubCallbackPath || u.RawQuery != "" || u.Fragment != "" {
		errs = append(errs, fmt.Errorf("%s must end in %s with no query",
			name, GitHubCallbackPath))
	}
	if a.Proxy.Enabled {
		// The groups may be the proxy's.
		return errs
	}
	for _, group := range a.Allow.Groups {
		if !githubGroup.MatchString(strings.TrimSpace(group)) {
			errs = append(errs, fmt.Errorf("dashboard.auth.allow.groups "+
				"entry %q is not a GitHub organization (acme) or team "+
				"(acme/platform)", group))
		}
	}
	return errs
}

func validateGitHubURL(raw string) []error {
	if err := secureURL("dashboard.auth.github.url", raw); err != nil {
		return []error{err}
	}
	u, _ := url.Parse(raw)
	if strings.Trim(u.Path, "/") != "" || u.RawQuery != "" ||
		u.Fragment != "" {
		return []error{fmt.Errorf("dashboard.auth.github.url %q must be "+
			"the server's address alone, such as "+
			"https://github.example.com", raw)}
	}
	return nil
}
