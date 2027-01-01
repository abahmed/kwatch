package incident

import (
	"testing"
	"time"
)

// An announcement the scope let in that never went out (dropped before
// the digest) is untold; a held one is on its way, a delivered one is
// told, and one the scope kept out or never judged counts as announced.
func TestUntoldFollowsWhatReachedPeople(t *testing.T) {
	at := time.Date(2026, 10, 8, 8, 0, 0, 0, time.UTC)
	dropped := Incident{Announced: at, Scope: ScopeIn}
	held := dropped
	held.Held = true
	told := dropped
	told.sent.told = true
	for _, c := range []struct {
		name string
		p    Incident
		want bool
	}{
		{"never announced", Incident{}, true},
		{"dropped before it went out", dropped, true},
		{"held for the digest", held, false},
		{"delivered", told, false},
		{"kept out by the scope", Incident{Announced: at,
			Scope: ScopeOut}, false},
		{"never judged", Incident{Announced: at}, false},
	} {
		if got := c.p.Untold(); got != c.want {
			t.Errorf("%s: Untold() = %v, want %v", c.name, got, c.want)
		}
	}
}
