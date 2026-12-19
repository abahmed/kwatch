package dashboard

import (
	"time"
)

// userEntry is the person of one single sign-on session and when the
// session ends.
type userEntry struct {
	user  Identity
	until time.Time
}

// nonceOf is the random part of a session payload, the session's name.
func nonceOf(payload []byte) []byte {
	return payload[sessionNonceAt:sessionPayloadBytes]
}

// payloadSize reports a payload length of either kind of session.
func payloadSize(n int) bool {
	return n == sessionPayloadBytes || n == ssoPayloadBytes
}

// isSSO reports a session payload that carries the single sign-on flag.
func isSSO(payload []byte) bool {
	return len(payload) == ssoPayloadBytes &&
		payload[sessionPayloadBytes]&flagSSO != 0
}

// ssoEnded reports a single sign-on session past its own, shorter
// lifetime, when one is set.
func (s *sessions) ssoEnded(issued, now time.Time) bool {
	return s.ssoLifetime > 0 && !now.Before(issued.Add(s.ssoLifetime))
}

// addUser keeps the person of a new session. At the bound the session
// closest to its end is dropped: its owner is signed out, never left as
// somebody without a name. The caller holds s.mu.
func (s *sessions) addUser(
	nonce []byte, user Identity, until, now time.Time,
) {
	if s.users == nil {
		s.users = make(map[string]userEntry)
	}
	for id, e := range s.users {
		if !now.Before(e.until) {
			delete(s.users, id)
		}
	}
	for len(s.users) >= maxStoredSessions {
		var oldest string
		var at time.Time
		for id, e := range s.users {
			if oldest == "" || e.until.Before(at) {
				oldest, at = id, e.until
			}
		}
		delete(s.users, oldest)
	}
	s.users[recordID(nonce)] = userEntry{user: user, until: until}
}

// userOf is the person of a session. The caller holds s.mu.
func (s *sessions) userOf(nonce []byte, now time.Time) (Identity, bool) {
	e, ok := s.users[recordID(nonce)]
	if !ok || !now.Before(e.until) {
		return Identity{}, false
	}
	return e.user, true
}

// dropUser forgets the person of a session that signed out.
func (s *sessions) dropUser(nonce []byte) {
	s.mu.Lock()
	delete(s.users, recordID(nonce))
	s.mu.Unlock()
}

// usersOf are the people of the sessions in live, for the state file.
// The caller holds s.mu.
func (s *sessions) usersOf(live map[string]time.Time) map[string]Identity {
	if len(s.users) == 0 {
		return nil
	}
	out := make(map[string]Identity)
	for id, e := range s.users {
		if _, ok := live[id]; ok {
			out[id] = e.user
		}
	}
	return out
}

// restoreUsers takes the people read from the state file for the
// sessions that were kept. The caller holds s.mu.
func (s *sessions) restoreUsers(stored *storedSessions) {
	s.users = nil
	for id, user := range stored.loaded {
		until, ok := stored.records[id]
		if !ok {
			continue
		}
		if s.users == nil {
			s.users = make(map[string]userEntry)
		}
		s.users[id] = userEntry{user: user, until: until}
	}
	stored.loaded = nil
}
