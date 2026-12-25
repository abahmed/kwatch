package dashboard

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/delivery/webpush"
)

// subscribe signs a browser up under a sign-in that lasts.
func (b *pushBook) subscribe(
	sub webpush.Subscription, prefs pushPrefs, replaces string,
	now time.Time,
) error {
	return b.subscribeAs(pushOwner{Until: now.Add(pushSubLife)},
		sub, prefs, replaces, now)
}

// pushServer is a dashboard with a browser signed in and subscribed.
func pushServer(
	t *testing.T, now *time.Time,
) (*Server, *pusher, *http.Cookie) {
	t.Helper()
	s := NewServer(Options{Token: testToken, Password: testPassword},
		clock.Func(func() time.Time { return *now }))
	p, _ := newTestPusher(t, openPushStore(t))
	p.book.signedIn = s.auth.pushOwnerIn
	s.sources.push.Store(p)
	cookie := sessionCookieOf(t, signIn(s.Handler(), testPassword))
	if code := pushAs(s, cookie, "/api/push",
		subBody(chrome, "page")); code != http.StatusNoContent {
		t.Fatalf("subscribe: %d", code)
	}
	if len(p.book.targets(*now)) != 1 {
		t.Fatal("a signed-in browser gets no notifications")
	}
	return s, p, cookie
}

func pushAs(s *Server, c *http.Cookie, path, body string) int {
	req := httptest.NewRequest(http.MethodPost, path,
		strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(c)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w.Code
}

func TestPushesStopWhenTheBrowserSignsOut(t *testing.T) {
	now := testEpoch
	s, p, cookie := pushServer(t, &now)

	s.auth.sessions.revoke(cookie.Value)

	if n := len(p.book.targets(now)); n != 0 {
		t.Errorf("%d browsers told after signing out", n)
	}
}

func TestPushesStopWhenTheSessionEnds(t *testing.T) {
	now := testEpoch
	_, p, _ := pushServer(t, &now)
	now = testEpoch.Add(sessionLifetime - time.Minute)
	if len(p.book.targets(now)) != 1 {
		t.Fatal("stopped before the session ended")
	}
	now = testEpoch.Add(sessionLifetime)
	if n := len(p.book.targets(now)); n != 0 {
		t.Errorf("%d browsers told after the session ended", n)
	}
}

// A visit under a newer sign-in keeps the notifications past the end of
// the first one.
func TestPushesFollowTheNewestSignIn(t *testing.T) {
	now := testEpoch
	s, p, _ := pushServer(t, &now)
	now = testEpoch.Add(10 * time.Hour)
	newer := sessionCookieOf(t, signIn(s.Handler(), testPassword))
	if code := pushAs(s, newer, "/api/push/status",
		`{"endpoint":"`+chrome+`"}`); code != http.StatusOK {
		t.Fatalf("status: %d", code)
	}
	now = testEpoch.Add(sessionLifetime + time.Hour)
	if len(p.book.targets(now)) != 1 {
		t.Error("notifications ended with the older sign-in")
	}
}

// A person the rules no longer let in, or whose sign-in method is off,
// gets nothing more, though their session has not ended.
func TestPushesStopForAPersonNoLongerAllowed(t *testing.T) {
	now := testEpoch
	user := &Identity{Email: "a@example.com", Method: MethodProxy}
	owner := pushOwner{User: user, Until: now.Add(time.Hour)}
	a := NewAuth(testToken, testPassword, false,
		clock.Func(func() time.Time { return now }))
	if a.pushOwnerIn(owner, now) {
		t.Error("told with single sign-on off")
	}
	a.sso = &ssoAuth{proxy: &userProxy{},
		rules: AllowRules{Emails: []string{"a@example.com"}}}
	if !a.pushOwnerIn(owner, now) {
		t.Error("an allowed person is not told")
	}
	a.sso.rules = AllowRules{Emails: []string{"b@example.com"}}
	if a.pushOwnerIn(owner, now) {
		t.Error("told after the rules stopped letting them in")
	}
}

// Browsers kept by an older kwatch name no sign-in; they ask again at
// their next visit.
func TestPushesNeedASignIn(t *testing.T) {
	p, _ := newTestPusher(t, openPushStore(t))
	_ = p.book.subscribeAs(pushOwner{}, testSub(chrome),
		pushPrefs{Min: "page"}, "", testEpoch)
	if n := len(p.book.targets(testEpoch)); n != 0 {
		t.Errorf("%d browsers told without a sign-in", n)
	}
}
