package dashboard

import (
	"net/http"
	"time"
)

// pushRenewAfter is how much later a sign-in must end before renew
// writes it to the store again.
const pushRenewAfter = time.Hour

// pushOwner is the sign-in a browser asked for notifications under.
// kwatch pushes to the browser only while that sign-in holds: signing
// out, the end of the session or a rule that no longer lets the person
// in stops them, with the browser open or not.
type pushOwner struct {
	// Session is the record ID of the session; empty for the bearer
	// token and for a person a trusted proxy names.
	Session string `json:"session,omitempty"`
	// User is the person of a single sign-on.
	User *Identity `json:"user,omitempty"`
	// Until is when the sign-in ends.
	Until time.Time `json:"until,omitzero"`
}

// pushOwner is the sign-in behind r, which the middleware let in.
func (a *Auth) pushOwner(r *http.Request) pushOwner {
	now := a.sessions.now.Now()
	if token, ok := bearerToken(r); ok && a.validToken(token) {
		return pushOwner{Until: now.Add(pushSubLife)}
	}
	if id, ok := a.sessionIdentity(r); ok {
		return a.sessionOwner(r, id)
	}
	id, ok := a.proxyIdentity(r)
	if !ok {
		return pushOwner{}
	}
	life := a.sessions.lifetime
	if sso := a.sessions.ssoLifetime; sso > 0 && sso < life {
		life = sso
	}
	return pushOwner{User: &id, Until: now.Add(life)}
}

// sessionOwner is the owner of r's session cookie, whose person is id.
func (a *Auth) sessionOwner(r *http.Request, id Identity) pushOwner {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return pushOwner{}
	}
	info, ok := a.sessions.lookup(c.Value)
	if !ok {
		return pushOwner{}
	}
	o := pushOwner{Session: info.id, Until: info.until}
	if info.sso {
		o.User = &id
	}
	return o
}

// pushOwnerIn reports whether the sign-in o would still be let in.
func (a *Auth) pushOwnerIn(o pushOwner, now time.Time) bool {
	if !now.Before(o.Until) ||
		(o.Session != "" && a.sessions.ended(o.Session, now)) {
		return false
	}
	if o.User == nil {
		return o.Session == "" || a.passwordOn()
	}
	if a.sso == nil || (o.Session != "" && a.sso.signin == nil) ||
		(o.Session == "" && a.sso.proxy == nil) {
		return false
	}
	allowed, _ := a.sso.rules.Check(*o.User)
	return allowed
}

// ended reports whether the session of record ID id was signed out or
// is over.
func (s *sessions) ended(id string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stored != nil {
		until, ok := s.stored.records[id]
		return !ok || !now.Before(until)
	}
	for nonce := range s.revoked {
		if recordID([]byte(nonce)) == id {
			return true
		}
	}
	return false
}

// ownerIn reports whether the browser's sign-in holds. A browser kept
// by an older kwatch has no owner: it asks again at its next visit.
func (b *pushBook) ownerIn(o pushOwner, now time.Time) bool {
	if !now.Before(o.Until) {
		return false
	}
	return b.signedIn == nil || b.signedIn(o, now)
}

// renew moves a browser to the sign-in it is visiting with now, after
// dropping the browsers whose own sign-in ended.
func (b *pushBook) renew(endpoint string, o pushOwner, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	changed := b.prune(now)
	id := pushID(endpoint)
	if s, ok := b.state.Subs[id]; ok && (s.Owner.Session != o.Session ||
		o.Until.Sub(s.Owner.Until) > pushRenewAfter) {
		s.Owner, s.Seen = o, now
		b.state.Subs[id] = s
		changed = true
	}
	if changed {
		_ = b.save()
	}
}
