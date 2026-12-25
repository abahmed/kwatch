package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"k8s.io/klog/v2"
)

// signinFailure says why a sign-in at the provider did not end in a
// session: code is what the sign-in page shows, reason what is logged.
type signinFailure struct {
	code   string
	reason string
	email  string
}

func (f *signinFailure) Error() string { return f.reason }

// Codes of the sign-in page's ?reason= for a failed single sign-on.
const (
	reasonSSOFailed  = "sso_failed"
	reasonSSODenied  = "sso_denied"
	reasonSSOExpired = "sso_expired"
	reasonSSOBusy    = "sso_busy"
)

// signinURL is the sign-in page with the reason and, when the person
// was heading somewhere, where to (next is already a safe local path).
func signinURL(reason, next string) string {
	u := "/signin?reason=" + reason
	if next != "" && next != "/" {
		u += "&next=" + url.QueryEscape(next)
	}
	return u
}

// signinCallback serves GET /auth/<provider>/callback, where the provider sends
// the browser back. It counts as one attempt against the client's
// failure limit until it succeeds. Every refusal sends the browser to
// the sign-in page with a reason and logs the cause.
func (a *Auth) signinCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	attempt, reserved := a.reserve(r)
	if !reserved {
		limiter, _ := a.limiterFor(r)
		w.Header().Set("Retry-After",
			strconv.Itoa(int(limiter.retryAfter().Seconds())))
		http.Redirect(w, r, signinURL(reasonSSOBusy, ""), http.StatusSeeOther)
		return
	}
	http.SetCookie(w, a.clearFlow())
	id, next, fail := a.completeSignin(r)
	if fail != nil {
		a.noteProxyFailure(r)
		auditRefused(r, a.sso.signin.method(), fail.email, fail.reason)
		http.Redirect(w, r, signinURL(fail.code, next), http.StatusSeeOther)
		return
	}
	value, expires, err := a.sessions.issueFor(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	attempt.forgive()
	http.SetCookie(w, a.cookie(value, int(a.sessions.lifetime.Seconds()),
		expires.UTC().Format(http.TimeFormat)))
	auditOK(r, a.sso.signin.method(), id.Email)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// completeSignin checks the flow, asks the provider who signed in and
// applies the allow rules. It returns the person and where to send them.
func (a *Auth) completeSignin(
	r *http.Request,
) (Identity, string, *signinFailure) {
	flow, ok := a.readFlow(r)
	if !ok {
		return Identity{}, "", &signinFailure{reasonSSOExpired,
			"no sign-in in progress: the flow cookie is missing, " +
				"changed or expired", ""}
	}
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		return Identity{}, flow.Next, &signinFailure{reasonSSOFailed,
			"the provider refused the sign-in: " + cleanText(e, 64), ""}
	}
	if !sameSecret(q.Get("state"), flow.State) {
		return Identity{}, flow.Next, &signinFailure{reasonSSOFailed,
			"the state does not match this browser's sign-in", ""}
	}
	id, err := a.sso.signin.identify(r.Context(), q.Get("code"), flow)
	if err != nil {
		return Identity{}, flow.Next, asFailure(err)
	}
	id.Groups = boundGroups(id.Groups, a.sso.rules.Groups)
	if allowed, why := a.sso.rules.Check(id); !allowed {
		return Identity{}, flow.Next, &signinFailure{reasonSSODenied, why, id.Email}
	}
	return id, flow.Next, nil
}

func asFailure(err error) *signinFailure {
	var f *signinFailure
	if errors.As(err, &f) {
		return f
	}
	return &signinFailure{code: reasonSSOFailed, reason: err.Error()}
}

// identify exchanges the code (with the PKCE verifier) and reads who
// the verified ID token names. The access and refresh tokens are not
// looked at and not kept.
func (o *oidcAuth) identify(
	ctx context.Context, code string, flow oidcFlow,
) (Identity, error) {
	if code == "" {
		return Identity{}, errors.New("the callback has no code")
	}
	rd, err := o.discover(ctx)
	if err != nil {
		return Identity{}, fmt.Errorf("provider discovery: %w", err)
	}
	ctx, cancel := context.WithTimeout(httpContext(ctx), oidcTimeout)
	defer cancel()
	tok, err := rd.cfg.Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("code exchange: %w", err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return Identity{}, errNoIDToken
	}
	return o.readIDToken(ctx, rd.verifier, raw, flow.Nonce)
}

// readIDToken verifies the signature, issuer, audience and expiry, then
// the nonce, and reads the identity.
func (o *oidcAuth) readIDToken(
	ctx context.Context, v *oidc.IDTokenVerifier, raw, nonce string,
) (Identity, error) {
	tok, err := v.Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("id token: %w", err)
	}
	if !sameSecret(tok.Nonce, nonce) {
		return Identity{}, errors.New("id token: the nonce does not match")
	}
	var claims map[string]any
	if err := tok.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("id token claims: %w", err)
	}
	if err := o.checkToken(tok, claims); err != nil {
		return Identity{}, err
	}
	id, err := identityFromClaims(claims, o.names, MethodOIDC)
	if err != nil {
		return Identity{}, &signinFailure{reasonSSOFailed, err.Error(), ""}
	}
	if !o.hostedOK(claims) {
		return Identity{}, &signinFailure{reasonSSODenied, "the ID token's " +
			"hd claim is not the hostedDomain", id.Email}
	}
	if id.GroupsUnknown {
		klog.V(1).InfoS("OIDC groups not sent (overage); a group rule "+
			"cannot match", "component", "dashboard-server",
			"user", logText(id.Email))
	}
	return id, nil
}

// checkToken adds to go-oidc's checks: a token with several audiences
// must name this client as its authorized party (azp), or it was made
// for another client that merely lists ours.
func (o *oidcAuth) checkToken(
	tok *oidc.IDToken, claims map[string]any,
) error {
	if len(tok.Audience) > 1 &&
		claimString(claims, "azp") != o.opts.ClientID {
		return errors.New("id token: it has several audiences and its " +
			"azp is not this client")
	}
	return nil
}

// hostedOK applies hostedDomain: Google says which Workspace domain an
// account belongs to in hd, and an address of that domain on a consumer
// account has none.
func (o *oidcAuth) hostedOK(claims map[string]any) bool {
	want := strings.TrimSpace(o.opts.HostedDomain)
	return want == "" || strings.EqualFold(claimString(claims, "hd"), want)
}
