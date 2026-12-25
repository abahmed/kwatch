package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2"
	"k8s.io/klog/v2"
)

// errGitHubRefused is GitHub saying no: not a member, or the app may
// not look.
var errGitHubRefused = errors.New("GitHub refused the request")

// maxGitHubBody bounds an answer read from GitHub.
const maxGitHubBody = 1 << 20

// memberOf is the first allowed group the person is an active member
// of, as the rule writes it: "org" or "org/team-slug". kwatch asks only
// about the groups of the rules, so it never learns of any other.
func (g *githubAuth) memberOf(
	ctx context.Context, token, login string,
) ([]string, error) {
	refused := ""
	for _, rule := range g.rules.Groups {
		org, team, isTeam := strings.Cut(rule, "/")
		path := "/user/memberships/orgs/" + url.PathEscape(org)
		if isTeam {
			path = "/orgs/" + url.PathEscape(org) + "/teams/" +
				url.PathEscape(team) + "/memberships/" +
				url.PathEscape(login)
		}
		var membership struct {
			State string `json:"state"`
		}
		err := g.read(ctx, token, path, &membership)
		switch {
		case errors.Is(err, errGitHubRefused):
			refused = org
		case err != nil:
			return nil, fmt.Errorf("asking about %s: %w", rule, err)
		case membership.State == "active":
			return []string{rule}, nil
		}
	}
	if refused != "" {
		return nil, &signinFailure{reasonSSODenied, "no allow rule " +
			"matches; GitHub did not confirm membership of " + refused +
			": the person is not in it, or the app is not installed " +
			"there with the organization permission Members (read-only)",
			""}
	}
	return nil, nil
}

// read gets one API path as JSON with the person's token.
func (g *githubAuth) read(
	ctx context.Context, token, path string, out any,
) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		g.api+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := githubClient(ctx).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound,
		resp.StatusCode == http.StatusForbidden &&
			resp.Header.Get("X-RateLimit-Remaining") != "0" &&
			resp.Header.Get("Retry-After") == "":
		return errGitHubRefused
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("GitHub answered %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxGitHubBody)).
		Decode(out)
}

// revoke gives the person's token up: kwatch needs it for the sign-in
// only. A failure is logged and changes nothing else; the token expires
// on its own.
func (g *githubAuth) revoke(ctx context.Context, token string) {
	body, _ := json.Marshal(map[string]string{"access_token": token})
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		g.api+"/applications/"+url.PathEscape(g.cfg.ClientID)+"/token",
		bytes.NewReader(body))
	if err != nil {
		return
	}
	req.SetBasicAuth(g.cfg.ClientID, g.cfg.ClientSecret)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := githubClient(ctx).Do(req)
	if err != nil {
		klog.V(1).InfoS("GitHub sign-in token was not revoked",
			"component", "dashboard-server", "err", err)
		return
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		klog.V(1).InfoS("GitHub sign-in token was not revoked",
			"component", "dashboard-server", "status", resp.StatusCode)
	}
}

// githubClient is the client httpContext put in ctx.
func githubClient(ctx context.Context) *http.Client {
	return oauth2.NewClient(ctx, nil)
}
