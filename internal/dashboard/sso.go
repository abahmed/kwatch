package dashboard

import (
	"net/http"
	"sync"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/clock"
)

// AuthOptions add single sign-on to the shared password. The zero value
// is the shared password and token alone.
type AuthOptions struct {
	// NoPassword refuses the shared password sign-in (POST /login).
	// The bearer token still works.
	NoPassword bool
	// Allow says who may see the dashboard once signed in by a
	// provider or a proxy. With none, nobody is allowed.
	Allow AllowRules
	// Proxy reads the user from a trusted authenticating proxy.
	Proxy *ProxyOptions
	// OIDC signs people in with an OpenID Connect provider.
	OIDC *OIDCOptions
	// GitHub signs people in with a GitHub App. OIDC wins when both
	// are set (configuration validation refuses that).
	GitHub *GitHubOptions
	// SessionLifetime, when set, ends a single sign-on session sooner
	// than the session lifetime does: a person disabled at the provider
	// keeps access no longer than this. 0 keeps the session lifetime.
	SessionLifetime time.Duration
}

// enabled reports whether some single sign-on method is on.
func (o AuthOptions) enabled() bool {
	return o.Proxy != nil || o.OIDC != nil || o.GitHub != nil
}

// redirectURL is where the provider sends the browser back to.
func (o AuthOptions) redirectURL() string {
	if o.OIDC != nil {
		return o.OIDC.RedirectURL
	}
	if o.GitHub != nil {
		return o.GitHub.RedirectURL
	}
	return ""
}

// ssoAuth is the single sign-on part of Auth. It is nil when none is
// configured, and every check then behaves as it did before.
type ssoAuth struct {
	rules      AllowRules
	noPassword bool
	proxy      *userProxy
	signin     signinMethod
	now        clock.Clock

	// seen limits one log line per person and reason, so a page that
	// polls does not fill the log with the same line: key to the time
	// its line may be written again. budget limits the refusal lines
	// of all keys together, so a flood of different ones cannot fill
	// the log either. Both are guarded by seenMu.
	seenMu       sync.Mutex
	seen         map[string]time.Time
	budgetStart  time.Time
	budgetLogged int
}

// newSSO builds the single sign-on part, or nil when none is on. A
// method that cannot be set up is logged and left off: the password
// (unless refused) and the token keep working, and nobody is let in by
// a half-configured method.
func newSSO(opts AuthOptions, now clock.Clock) *ssoAuth {
	if !opts.enabled() && !opts.NoPassword {
		return nil
	}
	s := &ssoAuth{rules: opts.Allow.normalized(), noPassword: opts.NoPassword,
		now: now, seen: make(map[string]time.Time)}
	if opts.Proxy != nil {
		p, err := newUserProxy(*opts.Proxy, now)
		if err != nil {
			klog.ErrorS(err, "dashboard proxy sign-in is off",
				"component", "dashboard-server")
		} else {
			s.proxy = p
		}
	}
	switch {
	case opts.OIDC != nil:
		s.signin = newOIDCAuth(*opts.OIDC, now)
	case opts.GitHub != nil:
		s.signin = newGitHubAuth(*opts.GitHub, s.rules)
	}
	if s.rules.Empty() && (s.proxy != nil || s.signin != nil) {
		klog.InfoS("WARNING: dashboard single sign-on is on but "+
			"dashboard.auth.allow has no rule, so nobody is let in",
			"component", "dashboard-server")
	}
	return s
}

// auditOK logs a sign-in. It names the person and the method, never a
// token or a password.
func auditOK(r *http.Request, method, email string) {
	klog.InfoS("dashboard sign-in", "component", "dashboard-server",
		"method", method, "user", logText(email), "remote", remoteHost(r))
}

// auditOut logs a sign-out.
func auditOut(r *http.Request, method, email string) {
	klog.InfoS("dashboard sign-out", "component", "dashboard-server",
		"method", method, "user", logText(email), "remote", remoteHost(r))
}

// auditRefused logs a sign-in that failed. email is empty when the
// person is not known (a wrong password, a token that did not verify).
func auditRefused(r *http.Request, method, email, reason string) {
	klog.InfoS("dashboard sign-in refused", "component", "dashboard-server",
		"method", method, "user", logText(email), "reason", cleanText(reason, 300),
		"remote", remoteHost(r))
}

// auditRefusedOnce is auditRefused for the proxy sign-in (a request has
// no sign-in of its own there) at most once a minute for the same
// person and reason, and at most maxRefusalsPerMinute a minute in all.
func (s *ssoAuth) auditRefusedOnce(r *http.Request, email, reason string) {
	key := "refused\x00" + email + "\x00" + reason
	if s.firstWithin(key, time.Minute) && s.refusalBudget() {
		auditRefused(r, MethodProxy, email, reason)
	}
}

// maxRefusalsPerMinute bounds the refusals logged for a trusted path
// that sends one bad assertion after another.
const maxRefusalsPerMinute = 30

// refusalBudget reports whether one more refusal may be logged in this
// minute, and counts it.
func (s *ssoAuth) refusalBudget() bool {
	now := s.now.Now()
	s.seenMu.Lock()
	defer s.seenMu.Unlock()
	if s.budgetStart.IsZero() || now.Sub(s.budgetStart) >= time.Minute {
		s.budgetStart, s.budgetLogged = now, 0
	}
	if s.budgetLogged >= maxRefusalsPerMinute {
		return false
	}
	s.budgetLogged++
	return true
}

// auditOKOnce logs that a person came in through a proxy, which has no
// sign-in request of its own: once an hour per person, not once per
// request.
func (s *ssoAuth) auditOKOnce(r *http.Request, method, email string) {
	if s.firstWithin("ok\x00"+method+"\x00"+email, time.Hour) {
		auditOK(r, method, email)
	}
}

// firstWithin reports whether key was not seen in the last ttl, and
// notes it. When the table is full, the keys whose time has passed
// are dropped; if it is still full the new key is not kept, so a
// stream of different keys never makes the table forget the ones in
// it (its lines are held back by the refusal budget instead).
func (s *ssoAuth) firstWithin(key string, ttl time.Duration) bool {
	now := s.now.Now()
	s.seenMu.Lock()
	defer s.seenMu.Unlock()
	if until, ok := s.seen[key]; ok && now.Before(until) {
		return false
	}
	if len(s.seen) >= maxSeenRefusals {
		for k, until := range s.seen {
			if !now.Before(until) {
				delete(s.seen, k)
			}
		}
	}
	if len(s.seen) < maxSeenRefusals {
		s.seen[key] = now.Add(ttl)
	}
	return true
}

// maxSeenRefusals bounds the refusals remembered for auditRefusedOnce.
const maxSeenRefusals = 512

// logText is s fit for a log line: no control characters, bounded.
func logText(s string) string { return cleanText(s, maxEmailLength) }
