//go:build browser

package dashboard

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// meServer answers GET /api/me as a signed-in person (the rest is the
// ordinary test dashboard).
func meServer(t *testing.T, me string) *httptest.Server {
	t.Helper()
	inner := browserServed(browserIssues()).Handler()
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/me" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(me))
				return
			}
			inner.ServeHTTP(w, r)
		}))
	t.Cleanup(srv.Close)
	return srv
}

// signOutShown says whether Sign out takes room in the open phone menu,
// and what the menu's identity row says.
const signOutShown = `(() => {
  const b = document.querySelector("[data-signout]");
  const w = document.querySelector("[data-who]");
  return (b.getClientRects().length ? "shown" : "hidden") + "|" +
    w.textContent.trim();
})()`

// A person behind a proxy is signed out by the proxy: the phone menu
// shows who they are and no Sign out. A person kwatch signed in keeps
// it.
func TestBrowserPhoneMenuHidesSignOutForProxyUsers(t *testing.T) {
	cases := map[string]struct{ me, want string }{
		"proxy": {`{"method":"proxy","email":"carol@example.com",` +
			`"canSignOut":false}`, "hidden|carol@example.com"},
		"oidc": {`{"method":"oidc","email":"dave@example.com",` +
			`"canSignOut":true}`, "shown|dave@example.com"},
	}
	for name, tc := range cases {
		srv := meServer(t, tc.me)
		tab := pagingTab(t, srv, 390, 844, "/issues", "[data-menu-btn]")
		err := chromedp.Do(tab, chromedp.Focus("[data-menu-btn]"))
		if err != nil {
			t.Fatal(err)
		}
		key(t, tab, kb.Enter)
		if got := evalString(t, tab, signOutShown); got != tc.want {
			t.Errorf("%s: sign-out row and identity = %q, want %q", name,
				got, tc.want)
		}
	}
}
