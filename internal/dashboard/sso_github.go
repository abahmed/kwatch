package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/oauth2"
)

// GitHubOptions sign people in with a GitHub App (or OAuth App) the
// operator registered: the web application flow with PKCE and state.
type GitHubOptions struct {
	// URL is the GitHub server; empty is https://github.com.
	URL          string
	ClientID     string
	ClientSecret string
	// RedirectURL is the address of the callback this server serves.
	RedirectURL string
}

// Paths of the GitHub sign-in, served without a session.
const (
	githubLoginPath    = "/auth/github/login"
	githubCallbackPath = "/auth/github/callback"
)

const publicGitHub = "https://github.com"

// githubAuth is the GitHub sign-in. GitHub speaks no OpenID Connect to
// applications: kwatch asks its API who the person is, with a token it
// revokes right after.
type githubAuth struct {
	cfg   oauth2.Config
	api   string
	rules AllowRules
}

func newGitHubAuth(o GitHubOptions, rules AllowRules) *githubAuth {
	base := strings.TrimRight(strings.TrimSpace(o.URL), "/")
	if base == "" {
		base = publicGitHub
	}
	return &githubAuth{
		api: githubAPI(base), rules: rules,
		cfg: oauth2.Config{
			ClientID: o.ClientID, ClientSecret: o.ClientSecret,
			RedirectURL: o.RedirectURL,
			// A GitHub App has its permissions from its registration
			// and ignores these; an OAuth App needs them.
			Scopes: []string{"read:org", "user:email"},
			Endpoint: oauth2.Endpoint{
				AuthURL:   base + "/login/oauth/authorize",
				TokenURL:  base + "/login/oauth/access_token",
				AuthStyle: oauth2.AuthStyleInParams,
			},
		},
	}
}

// githubAPI is the REST address of a GitHub server: github.com and the
// *.ghe.com tenants have a host of their own for it, an Enterprise
// Server serves it below /api/v3.
func githubAPI(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	host := strings.ToLower(u.Host)
	if host == "github.com" || strings.HasSuffix(host, ".ghe.com") {
		return "https://api." + host
	}
	return base + "/api/v3"
}

func (g *githubAuth) label() string  { return "GitHub" }
func (g *githubAuth) method() string { return MethodGitHub }
func (g *githubAuth) paths() (login, callback string) {
	return githubLoginPath, githubCallbackPath
}

func (g *githubAuth) begin(
	_ context.Context, flow oidcFlow,
) (string, error) {
	return g.cfg.AuthCodeURL(flow.State,
		oauth2.S256ChallengeOption(flow.Verifier)), nil
}

// identify exchanges the code, asks GitHub who the person is and, when
// no address of theirs is allowed, whether they are in an organization
// or team of the allow rules. The token is revoked before it returns.
func (g *githubAuth) identify(
	ctx context.Context, code string, flow oidcFlow,
) (Identity, error) {
	if code == "" {
		return Identity{}, errors.New("the callback has no code")
	}
	ctx, cancel := context.WithTimeout(httpContext(ctx), oidcTimeout)
	defer cancel()
	tok, err := g.cfg.Exchange(ctx, code,
		oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("code exchange: %w", err)
	}
	defer g.revoke(ctx, tok.AccessToken)
	return g.person(ctx, tok.AccessToken)
}

func (g *githubAuth) person(
	ctx context.Context, token string,
) (Identity, error) {
	var user struct {
		Login string `json:"login"`
		Name  string `json:"name"`
	}
	if err := g.read(ctx, token, "/user", &user); err != nil {
		return Identity{}, fmt.Errorf("reading the user: %w", err)
	}
	if user.Login == "" {
		return Identity{}, errors.New("GitHub named no user")
	}
	id := Identity{Name: cleanText(user.Name, maxEmailLength),
		Method: MethodGitHub}
	if id.Name == "" {
		id.Name = cleanText(user.Login, maxEmailLength)
	}
	var err error
	if id.Email, err = g.email(ctx, token); err != nil {
		return Identity{}, err
	}
	if allowed, _ := g.rules.Check(id); allowed {
		return id, nil
	}
	id.Groups, err = g.memberOf(ctx, token, user.Login)
	if err != nil {
		var f *signinFailure
		if errors.As(err, &f) {
			f.email = id.Email
		}
		return Identity{}, err
	}
	return id, nil
}

// email is the person's address: of those GitHub verified, the first
// that an email or domain rule allows (a work address is often not the
// primary one), else the primary.
func (g *githubAuth) email(
	ctx context.Context, token string,
) (string, error) {
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	err := g.read(ctx, token, "/user/emails?per_page=100", &emails)
	if errors.Is(err, errGitHubRefused) {
		return "", &signinFailure{reasonSSOFailed, "GitHub does not let " +
			"kwatch read the person's email addresses: give the app the " +
			"account permission Email addresses (read-only)", ""}
	}
	if err != nil {
		return "", fmt.Errorf("reading the email addresses: %w", err)
	}
	primary := ""
	for _, e := range emails {
		address := cleanEmail(e.Email)
		if !e.Verified || address == "" {
			continue
		}
		if ok, _ := g.rules.Check(Identity{Email: address}); ok {
			return address, nil
		}
		if e.Primary {
			primary = address
		}
	}
	if primary == "" {
		return "", &signinFailure{reasonSSODenied,
			"the GitHub account has no verified primary address", ""}
	}
	return primary, nil
}
