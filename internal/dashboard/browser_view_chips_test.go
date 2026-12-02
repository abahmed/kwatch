//go:build browser

package dashboard

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// openViewsMenu opens the Views menu with a click, unless it is open.
func openViewsMenu(t *testing.T, tab context.Context) {
	t.Helper()
	err := chromedp.Do(tab, jsDo(`const b = document.querySelector(
	  ".qv-menu-btn");
	  if (b.getAttribute("aria-expanded") !== "true") b.click()`),
		chromedp.WaitVisible(chromedp.CSS(".qv-menu-pop [role=menuitem]")))
	if err != nil {
		t.Fatal(err)
	}
}

// closeViewsMenu closes it with Escape.
func closeViewsMenu(t *testing.T, tab context.Context) {
	t.Helper()
	err := chromedp.Do(tab, chromedp.KeyEvent(kb.Escape),
		chromedp.Sleep(100*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
}

// chipsNow is the suggested quick view chips as "id:count" (the one
// shown ends in "*"), then the saved view chips' text, then whether
// the Views button shows.
const chipsNow = `[[...document.querySelectorAll(".qv-bar .qv-sug")]
  .map((b) => b.dataset.qv + ":" + b.querySelector(".fc-n").textContent +
    (b.getAttribute("aria-pressed") === "true" ? "*" : "")).join(","),
  [...document.querySelectorAll(".qv-bar .qv-mine")].map((b) =>
    b.textContent + (b.getAttribute("aria-pressed") === "true" ?
    "*" : "")).join(","),
  !!document.querySelector(".qv-menu-btn").getClientRects().length
].join("|")`

// presetAnswer is the list answer with presetCounts (nil: an older
// server, without it).
func presetAnswer(counts map[string]any) map[string]any {
	ans := listAnswer(false)
	if counts != nil {
		ans["presetCounts"] = counts
	}
	return ans
}

// At most three quick views are suggested, by priority, each with its
// count; one with no issues is left out, and the one shown always
// keeps its chip. An older server without counts gets the first three,
// and nothing to suggest leaves only the Views menu.
func TestBrowserQuickViewSuggestions(t *testing.T) {
	some := map[string]any{"unacked": 4, "today": 0, "long": 2,
		"cleanup": 1, "resolved": 3, "ongoing": 5, "stopped": 0}
	none := map[string]any{"unacked": 0, "today": 0, "long": 0,
		"cleanup": 0, "resolved": 0, "ongoing": 0, "stopped": 0}
	for _, c := range []struct {
		name   string
		counts map[string]any
		path   string
		want   string
	}{
		{"top three", some, "/issues", "unacked:4,long:2,cleanup:1||true"},
		{"shown kept", some, "/issues?status=active&bucket=ongoing",
			"unacked:4,long:2,ongoing:5*||true"},
		{"shown at 0", some, "/issues?status=resolved&stopped=true",
			"unacked:4,long:2,stopped:0*||true"},
		{"old server", nil, "/issues", "unacked:,today:,long:||true"},
		{"nothing", none, "/issues", "||true"},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := listsServer(t, map[string]any{
				"/api/incidents": presetAnswer(c.counts)})
			tab := pagingTab(t, srv, 1280, 900, c.path,
				"#issues-table tbody tr")
			if got := evalString(t, tab, chipsNow); got != c.want {
				t.Errorf("chips %q, want %q", got, c.want)
			}
		})
	}
}

// fiveViews are five saved views: the default (used long ago), two
// used at known times and two kept before views recorded their use.
const fiveViews = `localStorage.setItem("kwatch.view", JSON.stringify({
  views: [
    { name: "Plain", query: "?status=all" },
    { name: "Urgent", query: "?status=active&severity=page", used: 1 },
    { name: "Resolved", query: "?status=resolved", used: 5 },
    { name: "Shop", query: "?status=active&q=shop" },
    { name: "Notify", query: "?status=active&severity=notify",
      used: 9, isDefault: true }] })), ""`

// menuViews is the saved views of the Views menu ("name/note", the one
// shown ends in "*"), then its quick views as "id:count".
const menuViews = `[[...document.querySelectorAll(
  ".qv-menu-pop [role=group][aria-label='Saved views'] [role=menuitem]")]
  .map((m) => m.querySelector(".dd-label").textContent + "/" +
    ((m.querySelector(".qv-mi-note") || {}).textContent || "") +
    (m.getAttribute("aria-current") === "true" ? "*" : "")).join(","),
  [...document.querySelectorAll(".qv-menu-pop [data-qvm]")]
  .map((m) => m.dataset.qvm + ":" + m.querySelector(".dd-n").textContent)
  .join(",")].join("|")`

// At most three saved views are chips: the default first, then the
// most recently used; the rest are in the Views menu, which lists them
// all (default marked) and every quick view with its count. Opening a
// view records its use, and the view shown always keeps its chip.
func TestBrowserSavedViewChipsDefaultThenRecent(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/incidents": presetAnswer(
		map[string]any{"unacked": 4, "today": 1, "long": 2, "cleanup": 0,
			"resolved": 3, "ongoing": 5, "stopped": 0})})
	tab := pagingTab(t, srv, 1280, 900, "/issues?status=active",
		"#issues-table tbody tr")
	evalString(t, tab, fiveViews)
	goTo(t, tab, srv.URL, "/issues?status=active")
	saved := func() string {
		return evalString(t, tab, `[...document.querySelectorAll(
		  ".qv-bar .qv-mine")].map((b) => b.textContent +
		  (b.getAttribute("aria-pressed") === "true" ? "*" : "")).join()`)
	}
	if got := saved(); got != "Notify · default,Resolved,Urgent" {
		t.Errorf("chips: %q", got)
	}
	openViewsMenu(t, tab)
	want := "Notify/default,Resolved/,Urgent/,Plain/,Shop/|unacked:4," +
		"today:1,long:2,cleanup:0,resolved:3,ongoing:5,stopped:0,save:,edit:"
	if got := evalString(t, tab, menuViews); got != want {
		t.Errorf("menu: %q, want %q", got, want)
	}
	// "Shop" from the menu: shown (so a chip) and now the most recent.
	err := chromedp.Do(tab, jsDo(`[...document.querySelectorAll(
	  ".qv-menu-pop [role=menuitem]")].find((m) =>
	  m.textContent.startsWith("Shop")).click()`),
		chromedp.Sleep(600*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	got := evalString(t, tab, `location.search`) + "|" + saved()
	if got != "?status=active&q=shop|Notify · default,Shop*,Resolved" {
		t.Errorf("after Shop: %q", got)
	}
	// A view shown that is not among the three still gets its chip.
	goTo(t, tab, srv.URL, "/issues?status=all")
	if got := saved(); got != "Notify · default,Shop,Plain*" {
		t.Errorf("Plain shown: %q", got)
	}
}

// viewsMenuState is whether the Views menu is open, the button's
// aria-expanded, and what has the focus ("button", or a menu entry's
// text).
const viewsMenuState = `(() => {
  const btn = document.querySelector(".qv-menu-btn");
  const a = document.activeElement;
  return [!document.querySelector(".qv-menu-pop").hidden,
    btn.getAttribute("aria-expanded"), a === btn ? "button" :
    a && a.getAttribute("role") === "menuitem" ?
      a.querySelector(".dd-label").textContent : a && a.tagName].join("|");
})()`

// viewsKeys presses each key, then reads viewsMenuState.
func viewsKeys(t *testing.T, tab context.Context, ks ...string) string {
	t.Helper()
	for _, k := range ks {
		err := chromedp.Do(tab, chromedp.KeyEvent(k),
			chromedp.Sleep(120*time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
	}
	return evalString(t, tab, viewsMenuState)
}

// The Views menu works from the keyboard: Enter or the down arrow on
// the button opens it on its first entry, the arrows, Home and End
// move, Escape closes it and gives the focus back, Enter picks an
// entry, and a click outside closes it. "Save current view…" and "Edit
// views" open View options.
func TestBrowserViewsMenuKeyboard(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/incidents": presetAnswer(
		map[string]any{"unacked": 4, "today": 1, "long": 2, "cleanup": 0,
			"resolved": 3, "ongoing": 5, "stopped": 0})})
	tab := pagingTab(t, srv, 1280, 900, "/issues?status=active",
		"#issues-table tbody tr")
	if err := chromedp.Do(tab, chromedp.Focus(".qv-menu-btn")); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		keys []string
		want string
	}{
		{[]string{kb.Enter}, "true|true|Not acknowledged"},
		{[]string{kb.ArrowDown}, "true|true|New today"},
		{[]string{kb.End}, "true|true|Edit views"},
		{[]string{kb.Home, kb.ArrowUp}, "true|true|Not acknowledged"},
		{[]string{kb.Escape}, "false|false|button"},
		{[]string{kb.ArrowDown, kb.ArrowDown, kb.ArrowDown, kb.ArrowDown},
			"true|true|Cleanup"},
	}
	for _, s := range steps {
		if got := viewsKeys(t, tab, s.keys...); got != s.want {
			t.Fatalf("%q: %q, want %q", s.keys, got, s.want)
		}
	}
	got := viewsKeys(t, tab, kb.Enter)
	if got != "false|false|button" || evalString(t, tab,
		`location.search`) != "?status=active&bucket=cleanup" {
		t.Errorf("picked Cleanup: %q, %s", got,
			evalString(t, tab, `location.search`))
	}
	openViewsMenu(t, tab)
	err := chromedp.Do(tab, chromedp.MouseClickXY(700, 20),
		chromedp.Sleep(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if got := evalString(t, tab, viewsMenuState); !strings.HasPrefix(got,
		"false|false") {
		t.Errorf("a click outside left it open: %q", got)
	}
	if err := chromedp.Do(tab, chromedp.Focus(".qv-menu-btn")); err != nil {
		t.Fatal(err)
	}
	viewsKeys(t, tab, kb.Enter, kb.End, kb.ArrowUp, kb.Enter)
	got = evalString(t, tab, `[!document.querySelector(".vopts-pop").hidden,
	  document.activeElement.name].join("|")`)
	if got != "true|view-name" {
		t.Errorf("Save current view…: %q", got)
	}
}
