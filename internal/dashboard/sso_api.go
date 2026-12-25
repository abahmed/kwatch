package dashboard

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/abahmed/kwatch/internal/clock"
)

// httpsURL reports whether raw is an https address, whatever the case
// of its scheme.
func httpsURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && strings.EqualFold(u.Scheme, "https")
}

// setupSSO builds the single sign-on part of a (nil with none
// configured) and what depends on it.
func (a *Auth) setupSSO(opts AuthOptions, now clock.Clock) {
	a.sso = newSSO(opts, now)
	a.sessions.ssoLifetime = opts.SessionLifetime
	a.vetProxyPeers()
	a.ssoSecure = a.sso != nil && a.sso.signin != nil &&
		httpsURL(opts.redirectURL())
}

// cookieSecure reports whether the cookies carry Secure: in shared
// mode, or when the sign-in redirect URL is https (the browser
// is on https even if kwatch is not told of the proxy).
func (a *Auth) cookieSecure() bool { return a.shared || a.ssoSecure }

// passwordOn reports whether the shared password sign-in is allowed.
func (a *Auth) passwordOn() bool {
	return a.sso == nil || !a.sso.noPassword
}

// sessionIdentity is the person of r's session cookie, or the shared
// password's anonymous identity. A single sign-on session counts only
// while that sign-in is on and the allow rules still let its person in, so a
// tighter rule takes effect without waiting for the session to end.
func (a *Auth) sessionIdentity(r *http.Request) (Identity, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return Identity{}, false
	}
	info, ok := a.sessions.lookup(c.Value)
	if !ok {
		return Identity{}, false
	}
	if info.sso {
		if a.sso == nil || a.sso.signin == nil {
			return Identity{}, false
		}
		if allowed, _ := a.sso.rules.Check(info.user); !allowed {
			return Identity{}, false
		}
		return info.user, true
	}
	if a.secret().password == "" || !a.passwordOn() {
		return Identity{}, false
	}
	return Identity{Method: MethodPassword}, true
}

// who is the person behind r: a session cookie, else the user a
// trusted proxy names. A bearer token is checked before, by check.
func (a *Auth) who(r *http.Request) (Identity, bool) {
	if id, ok := a.sessionIdentity(r); ok {
		return id, true
	}
	return a.proxyIdentity(r)
}

// meResponse answers GET /api/me.
type meResponse struct {
	Method string `json:"method"`
	Email  string `json:"email,omitempty"`
	Name   string `json:"name,omitempty"`
	// CanSignOut is false when kwatch holds no session to end (the
	// token, a proxy: the proxy signs people out).
	CanSignOut bool `json:"canSignOut"`
}

// meHandler serves GET /api/me behind the auth middleware.
func (a *Auth) meHandler(w http.ResponseWriter, r *http.Request) {
	if !onlyGet(w, r) {
		return
	}
	id, ok := a.who(r)
	if !ok {
		id = Identity{Method: MethodToken}
	}
	writeJSON(w, r, meResponse{
		Method: id.Method, Email: id.Email, Name: id.Name,
		CanSignOut: id.Method == MethodPassword || id.Method == MethodOIDC ||
			id.Method == MethodGitHub,
	})
}

// authInfo says how this server signs people in, for the sign-in page:
// whether the password is on and the single sign-on button. It is nil
// (left out) when single sign-on is not configured, so the answer is
// what it always was.
type authInfo struct {
	Password bool     `json:"password"`
	SSO      *ssoInfo `json:"sso,omitempty"`
}

type ssoInfo struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func (a *Auth) authInfo() *authInfo {
	if a.sso == nil {
		return nil
	}
	info := &authInfo{Password: a.passwordOn()}
	if a.sso.signin != nil {
		login, _ := a.sso.signin.paths()
		info.SSO = &ssoInfo{Name: a.sso.signin.label(), URL: login}
	}
	return info
}
