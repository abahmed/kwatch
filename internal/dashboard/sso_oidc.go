package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/clock"
)

// OIDCOptions sign people in with an OpenID Connect provider: the
// Authorization Code flow with PKCE, state and nonce.
type OIDCOptions struct {
	// Name is the provider's name on the button; empty is "SSO".
	Name         string
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURL is the address of the callback this server serves.
	RedirectURL string
	Scopes      []string
	EmailClaim  string
	NameClaim   string
	GroupsClaim string
	// HostedDomain, when set, is the Google Workspace domain the ID
	// token's hd claim must name.
	HostedDomain string
}

// Paths of the sign-in flow, served without a session.
const (
	oidcLoginPath    = "/auth/oidc/login"
	oidcCallbackPath = "/auth/oidc/callback"
)

// oidcReady is what discovery gives: the provider's endpoints and the
// verifier of its ID tokens.
type oidcReady struct {
	cfg      oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// oidcAuth is the OpenID Connect sign-in. Discovery runs on first use
// and again, no sooner than oidcRetry later, after it failed, so a
// provider that is down when kwatch starts does not keep people out
// once it is back. One discovery runs at a time, outside mu, so people
// asking meanwhile wait on it and nothing waits on a lock.
type oidcAuth struct {
	opts  OIDCOptions
	names claimNames
	now   clock.Clock

	flight flightGroup[*oidcReady]

	// mu guards the fields below and is never held during discovery.
	mu      sync.Mutex
	ready   *oidcReady
	retryAt time.Time
	lastErr error
}

const (
	oidcRetry   = 15 * time.Second
	oidcTimeout = 15 * time.Second
	defaultName = "SSO"
)

func newOIDCAuth(o OIDCOptions, now clock.Clock) *oidcAuth {
	if strings.TrimSpace(o.Name) == "" {
		o.Name = defaultName
	}
	return &oidcAuth{opts: o, now: now, names: claimNames{
		email: o.EmailClaim, name: o.NameClaim, groups: o.GroupsClaim,
	}.withDefaults()}
}

// discover reads the provider's discovery document once it can.
func (o *oidcAuth) discover(ctx context.Context) (*oidcReady, error) {
	if rd, err := o.known(); rd != nil || err != nil {
		return rd, err
	}
	return o.flight.do(ctx, "discovery", o.fetch)
}

// known is the provider once discovered, or the failure to wait out;
// both nil when discovery has to run.
func (o *oidcAuth) known() (*oidcReady, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ready != nil {
		return o.ready, nil
	}
	if o.now.Now().Before(o.retryAt) {
		return nil, o.lastErr
	}
	return nil, nil
}

// fetch runs discovery for every caller waiting on it: it is not tied
// to one request's context.
func (o *oidcAuth) fetch() (*oidcReady, error) {
	if rd, err := o.known(); rd != nil || err != nil {
		return rd, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oidcTimeout)
	defer cancel()
	p, err := oidc.NewProvider(httpContext(ctx), o.opts.Issuer)
	o.mu.Lock()
	defer o.mu.Unlock()
	if err != nil {
		o.retryAt, o.lastErr = o.now.Now().Add(oidcRetry), err
		return nil, err
	}
	var meta struct {
		Algs []string `json:"id_token_signing_alg_values_supported"`
	}
	_ = p.Claims(&meta)
	o.ready = &oidcReady{
		cfg: oauth2.Config{ClientID: o.opts.ClientID,
			ClientSecret: o.opts.ClientSecret, Endpoint: p.Endpoint(),
			RedirectURL: o.opts.RedirectURL, Scopes: o.scopes()},
		verifier: p.Verifier(&oidc.Config{ClientID: o.opts.ClientID,
			SupportedSigningAlgs: signingAlgs(meta.Algs), Now: o.now.Now}),
	}
	return o.ready, nil
}

// signingAlgs are the asymmetric algorithms the provider says it uses,
// or RS256, which every provider supports.
func signingAlgs(advertised []string) []string {
	var algs []string
	for _, a := range advertised {
		if slices.Contains(assertionAlgs, a) {
			algs = append(algs, a)
		}
	}
	if len(algs) == 0 {
		return []string{"RS256"}
	}
	return algs
}

// scopes are the configured scopes, always with openid.
func (o *oidcAuth) scopes() []string {
	scopes := slices.Clone(o.opts.Scopes)
	if len(scopes) == 0 {
		scopes = []string{"email", "profile"}
	}
	if !slices.Contains(scopes, oidc.ScopeOpenID) {
		scopes = append([]string{oidc.ScopeOpenID}, scopes...)
	}
	return scopes
}

// begin is the provider's sign-in page for this flow.
func (o *oidcAuth) begin(
	ctx context.Context, flow oidcFlow,
) (string, error) {
	rd, err := o.discover(ctx)
	if err != nil {
		return "", fmt.Errorf("discovery at %s: %w", o.opts.Issuer, err)
	}
	return rd.cfg.AuthCodeURL(flow.State,
		oauth2.S256ChallengeOption(flow.Verifier),
		oidc.Nonce(flow.Nonce)), nil
}

// signinStart serves GET /auth/<provider>/login?next=/path: it remembers
// the flow in a short-lived signed cookie and sends the browser to the
// provider. Nothing about it is kept on the server.
func (a *Auth) signinStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	flow, err := newOIDCFlow(safeNextPath(r.URL.Query().Get("next")),
		a.sso.now.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	target, err := a.sso.signin.begin(r.Context(), flow)
	if err != nil {
		klog.ErrorS(err, "dashboard sign-in could not start",
			"component", "dashboard-server",
			"method", a.sso.signin.method())
		http.Redirect(w, r, "/signin?reason=sso_failed", http.StatusSeeOther)
		return
	}
	http.SetCookie(w, a.flowCookie(flow))
	http.Redirect(w, r, target, http.StatusFound)
}

// safeNextPath keeps a ?next= to a path on this server: it starts with
// one "/" and has no backslash or control character.
func safeNextPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || raw == "" || raw[0] != '/' || strings.HasPrefix(raw, "//") ||
		strings.ContainsAny(raw, "\\") || u.Host != "" || u.Scheme != "" ||
		strings.IndexFunc(raw, func(r rune) bool {
			return r < ' ' || r == 0x7f
		}) >= 0 {
		return "/"
	}
	if strings.HasPrefix(raw, "/signin") || strings.HasPrefix(raw, "/auth/") {
		return "/"
	}
	return raw
}

var errNoIDToken = errors.New("the provider sent no id_token")
