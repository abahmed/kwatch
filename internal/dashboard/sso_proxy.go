package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/abahmed/kwatch/internal/clock"
)

// ProxyOptions read the user from an authenticating proxy in front of
// kwatch. They count only for a request from dashboard.trustedProxies.
type ProxyOptions struct {
	// Mode is "assertion" (a signed JWT in Header) or "header" (the
	// email in Header, a plain header the proxy sets).
	Mode   string
	Header string
	// JWKSURL publishes the assertion's keys; KeyURL has one public
	// key per key ID, with {kid} in it (AWS ALB). One of them in
	// assertion mode.
	JWKSURL string
	KeyURL  string
	// Issuer, Audience and Signer are checked when set.
	Issuer, Audience, Signer string
	EmailClaim, NameClaim    string
	GroupsClaim              string
	// NameHeader and GroupsHeader are plain headers of header mode.
	NameHeader, GroupsHeader string
	// SecretHeader names a header the proxy adds with Secret in it, so
	// a peer that is not the proxy (or a proxy rule that does not run)
	// cannot name a user. Both empty is no secret.
	SecretHeader, Secret string
}

// assertionVerifier checks a signed assertion and returns its claims.
type assertionVerifier interface {
	verify(ctx context.Context, raw string) (map[string]any, error)
}

// userProxy turns what a trusted proxy sends into an Identity.
type userProxy struct {
	opts   ProxyOptions
	names  claimNames
	verify assertionVerifier
}

// proxyTimeout bounds a key fetch made for one request.
const proxyTimeout = 10 * time.Second

func newUserProxy(o ProxyOptions, now clock.Clock) (*userProxy, error) {
	p := &userProxy{opts: o, names: claimNames{email: o.EmailClaim,
		name: o.NameClaim, groups: o.GroupsClaim}.withDefaults()}
	if strings.TrimSpace(o.Header) == "" {
		return nil, errors.New("dashboard.auth.proxy.header is empty")
	}
	if (o.SecretHeader == "") != (o.Secret == "") {
		return nil, errors.New("dashboard.auth.proxy.secretHeader " +
			"and its secret go together")
	}
	switch o.Mode {
	case "header":
		return p, nil
	case "assertion":
	default:
		return nil, fmt.Errorf("unknown proxy mode %q", o.Mode)
	}
	switch {
	case o.JWKSURL != "" && o.KeyURL == "":
		if o.Audience == "" {
			return nil, errors.New("assertion mode with jwksURL " +
				"needs an audience")
		}
		p.verify = newJWKSVerifier(o, now)
	case o.KeyURL != "" && o.JWKSURL == "":
		v, err := newALBVerifier(o, now)
		if err != nil {
			return nil, err
		}
		p.verify = v
	default:
		return nil, errors.New("assertion mode needs one of jwksURL " +
			"or keyURL")
	}
	return p, nil
}

// jwksVerifier checks an assertion against a published key set, with
// the issuer, audience and expiry checks of an ID token.
type jwksVerifier struct {
	verifier *oidc.IDTokenVerifier
}

func newJWKSVerifier(o ProxyOptions, now clock.Clock) *jwksVerifier {
	keys := oidc.NewRemoteKeySet(httpContext(context.Background()), o.JWKSURL)
	return &jwksVerifier{verifier: oidc.NewVerifier(o.Issuer, keys,
		&oidc.Config{
			ClientID:             o.Audience,
			SkipIssuerCheck:      o.Issuer == "",
			SupportedSigningAlgs: assertionAlgs,
			Now:                  now.Now,
		})}
}

// assertionAlgs are the signatures accepted: asymmetric only.
var assertionAlgs = []string{"RS256", "RS384", "RS512", "ES256",
	"ES384", "ES512", "PS256", "PS384", "PS512"}

func (j *jwksVerifier) verify(
	ctx context.Context, raw string,
) (map[string]any, error) {
	tok, err := j.verifier.Verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := tok.Claims(&claims); err != nil {
		return nil, err
	}
	return claims, nil
}

// httpContext carries the HTTP client the provider libraries use: a
// timeout, so a provider that hangs cannot hold a request.
func httpContext(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, &http.Client{Timeout: proxyTimeout})
}

// identity reads the person from r. The caller has already checked
// that the peer is a trusted proxy. Every header it reads must have
// exactly one value: a proxy that adds its header to what the client
// sent, instead of replacing it, leaves two, and which one is the
// proxy's cannot be told.
func (p *userProxy) identity(r *http.Request) (Identity, error) {
	raw, err := headerValue(r, p.opts.Header)
	if err != nil {
		return Identity{}, err
	}
	if raw == "" {
		return Identity{}, errNoProxyUser
	}
	if err := p.checkSecret(r); err != nil {
		return Identity{}, err
	}
	if p.verify == nil {
		return p.plainIdentity(r, raw)
	}
	ctx, cancel := context.WithTimeout(r.Context(), proxyTimeout)
	defer cancel()
	claims, err := p.verify.verify(httpContext(ctx), raw)
	if err != nil {
		return Identity{}, fmt.Errorf("the assertion did not verify: %w", err)
	}
	return identityFromClaims(claims, p.names, MethodProxy)
}

// headerValue is the one value of header name on r, trimmed: empty
// when the header is absent, an error when it has more than one.
func headerValue(r *http.Request, name string) (string, error) {
	values := r.Header.Values(name)
	switch len(values) {
	case 0:
		return "", nil
	case 1:
		return strings.TrimSpace(values[0]), nil
	}
	return "", fmt.Errorf("the %s header has %d values; the proxy must "+
		"replace the header, not add to what a client sent", name,
		len(values))
}

// checkSecret requires the proxy's shared secret header, when one is
// configured. The comparison takes the same time whatever matches.
func (p *userProxy) checkSecret(r *http.Request) error {
	if p.opts.SecretHeader == "" {
		return nil
	}
	got, err := headerValue(r, p.opts.SecretHeader)
	if err != nil {
		return err
	}
	if !sameSecret(got, p.opts.Secret) {
		return errors.New("the proxy's shared secret header is missing " +
			"or wrong")
	}
	return nil
}

// errNoProxyUser is a request the proxy did not name a user on.
var errNoProxyUser = errors.New("no user header")

// plainIdentity reads header mode: the email, and optionally a name and
// comma-separated groups, from headers a trusted proxy set.
func (p *userProxy) plainIdentity(
	r *http.Request, rawEmail string,
) (Identity, error) {
	email := cleanEmail(rawEmail)
	if email == "" {
		return Identity{}, errors.New("the header is not an email address")
	}
	id := Identity{Email: email, Method: MethodProxy}
	if h := p.opts.NameHeader; h != "" {
		name, err := headerValue(r, h)
		if err != nil {
			return Identity{}, err
		}
		id.Name = cleanText(name, 128)
	}
	if h := p.opts.GroupsHeader; h != "" {
		groups, err := headerValue(r, h)
		if err != nil {
			return Identity{}, err
		}
		id.Groups = trimAll(strings.Split(groups, ","))
	}
	return id, nil
}

// proxyIdentity is the person a trusted proxy names on r, who the rules
// allow. Headers from any other peer are ignored and removed, so
// nothing later reads them either. A refusal is logged (once a minute
// per person), with the email when the assertion verified.
func (a *Auth) proxyIdentity(r *http.Request) (Identity, bool) {
	s := a.sso
	if s == nil || s.proxy == nil {
		return Identity{}, false
	}
	if !a.peerTrusted(r) {
		r.Header.Del(s.proxy.opts.Header)
		return Identity{}, false
	}
	id, err := s.proxy.identity(r)
	switch {
	case errors.Is(err, errNoProxyUser):
		return Identity{}, false
	case err != nil:
		s.auditRefusedOnce(r, "", err.Error())
		return Identity{}, false
	}
	id.Groups = boundGroups(id.Groups, s.rules.Groups)
	if ok, why := s.rules.Check(id); !ok {
		s.auditRefusedOnce(r, id.Email, why)
		return Identity{}, false
	}
	s.auditOKOnce(r, MethodProxy, id.Email)
	return id, true
}
