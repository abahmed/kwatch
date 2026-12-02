//go:build browser

package dashboard

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// viewsNow is the saved views as "name|query|columns|default" lines.
const viewsNow = `KW.prefs.views().map((v) => [v.name, v.query,
  (v.cols || []).join(","), !!v.isDefault].join("|")).join("\n")`

// openViewOptions opens View options (unless open), then runs act.
func openViewOptions(t *testing.T, tab context.Context,
	act ...chromedp.Action[chromedp.Void]) {
	t.Helper()
	acts := append([]chromedp.Action[chromedp.Void]{openFilters(),
		jsDo(`const d = document.querySelector("[data-vopts]");
		  if (!d.classList.contains("is-open"))
		    d.querySelector("button").click()`),
		chromedp.WaitVisible(chromedp.CSS("[data-vo-save] input"))},
		act...)
	acts = append(acts, chromedp.Sleep(200*time.Millisecond))
	if err := chromedp.Do(tab, acts...); err != nil {
		t.Fatal(err)
	}
}

// jsDo runs script in the page as an action.
func jsDo(script string) chromedp.Action[chromedp.Void] {
	run := chromedp.Evaluate[bool](`(() => { ` + script +
		`; return true; })()`)
	return func(ctx context.Context, tg *chromedp.Target) (
		chromedp.Void, error) {
		_, err := run(ctx, tg)
		return chromedp.Void{}, err
	}
}

// openFilters opens the panel behind "Filters" (the quick views, the
// saved views and View options), unless it is open.
func openFilters() chromedp.Action[chromedp.Void] {
	return jsDo(`if (!document.querySelector(".content.f-open"))
	  document.querySelector("[data-ftoggle]").click()`)
}

// voAction clicks the action of the first saved view named text.
func voAction(text string) chromedp.Action[chromedp.Void] {
	return jsDo(`[...document.querySelectorAll(".vo-act")]
	  .find((b) => b.textContent === "` + text + `").click()`)
}

// voReady is visible once the Issues page is drawn.
const voReady = "[data-ftoggle]"

// goTo opens path on the Issues page and waits for it.
func goTo(t *testing.T, tab context.Context, base, path string) {
	t.Helper()
	err := chromedp.Do(tab, chromedp.Navigate(base+path),
		chromedp.WaitVisible(chromedp.CSS(voReady)),
		chromedp.Sleep(300*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
}

// pickSaved clicks the first saved view chip (it is in the toolbar,
// with the filters open or not).
func pickSaved(t *testing.T, tab context.Context) {
	t.Helper()
	err := chromedp.Do(tab, openFilters(), chromedp.Click(".qv-mine"),
		chromedp.Sleep(500*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
}

// A saved view keeps the filters (search and order too) and the
// columns; a click on it puts both back. It can be updated with what
// is shown now, renamed, made the default and deleted.
func TestBrowserSavedViewsKeepFiltersAndColumns(t *testing.T) {
	srv := listsServer(t, nil)
	tab := pagingTab(t, srv, 1280, 900,
		"/issues?status=active&severity=page&q=shop&sort=title", voReady)
	evalString(t, tab, `KW.prefs.setColumns(["title", "ack"]), ""`)
	openViewOptions(t, tab, chromedp.SendKeys("[data-vo-save] input", "Mine"),
		chromedp.Click(`[data-vo-save] button`))
	want := "Mine|?status=active&q=shop&severity=page&sort=title|" +
		"title,ack|false"
	if got := evalString(t, tab, viewsNow); got != want {
		t.Errorf("saved: %q, want %q", got, want)
	}

	evalString(t, tab, `KW.prefs.resetColumns(), ""`)
	goTo(t, tab, srv.URL, "/issues?status=resolved")
	pickSaved(t, tab)
	got := evalString(t, tab, `location.search + "|" +
	  KW.prefs.columns().join(",") + "|" + [...document.querySelectorAll(
	    "#issues-table thead th")].map((th) => th.className).join(" ")`)
	if !strings.HasPrefix(got,
		"?status=active&q=shop&severity=page&sort=title|title,ack|") ||
		!strings.Contains(got, "c-ack") || strings.Contains(got, "c-where") {
		t.Errorf("opened: %q", got)
	}

	goTo(t, tab, srv.URL, "/issues?status=active&severity=notify")
	evalString(t, tab, `KW.prefs.setColumns(["title", "dur"]), ""`)
	openViewOptions(t, tab, voAction("Update view"),
		chromedp.Click(".vo-def input"))
	want = "Mine|?status=active&severity=notify|title,dur|true"
	if got := evalString(t, tab, viewsNow); got != want {
		t.Errorf("updated: %q, want %q", got, want)
	}
	evalString(t, tab, `KW.prefs.resetColumns(), ""`)
	goTo(t, tab, srv.URL, "/issues")
	got = evalString(t, tab, `location.search + "|" +
	  KW.prefs.columns().join(",")`)
	if got != "?status=active&severity=notify|title,dur" {
		t.Errorf("default view: %q", got)
	}

	openViewOptions(t, tab, voAction("Rename"),
		chromedp.SetValue(".vo-rename", "Ops"),
		chromedp.SendKeys(".vo-rename", kb.Enter))
	openViewOptions(t, tab, chromedp.Click(".vo-def input"))
	want = "Ops|?status=active&severity=notify|title,dur|false"
	if got := evalString(t, tab, viewsNow); got != want {
		t.Errorf("renamed, not default: %q, want %q", got, want)
	}
	openViewOptions(t, tab, voAction("Delete"))
	if got := evalString(t, tab, viewsNow+` + "|" +
	  document.querySelectorAll(".qv-mine").length`); got != "|0" {
		t.Errorf("deleted: %q", got)
	}
}

// A view saved before views kept columns still opens its filters and
// leaves the columns shown as they are.
func TestBrowserOldSavedViewKeepsTheColumns(t *testing.T) {
	srv := listsServer(t, nil)
	tab := pagingTab(t, srv, 1280, 900, "/issues", voReady)
	evalString(t, tab, `localStorage.setItem("kwatch.view", JSON.stringify({
	  cols: ["title", "dur"], widths: { title: 300 },
	  views: [{ name: "Old", query: "?status=active&severity=page" }] })),
	  ""`)
	goTo(t, tab, srv.URL, "/issues")
	pickSaved(t, tab)
	got := evalString(t, tab, `location.search + "|" +
	  KW.prefs.columns().join(",") + "|" + KW.prefs.widths().title`)
	if got != "?status=active&severity=page|title,dur|300" {
		t.Errorf("old view: %q", got)
	}
}

// Without browser storage the Issues page still works, and saving a
// view says it could not be kept.
func TestBrowserSavedViewsWithoutStorage(t *testing.T) {
	srv := listsServer(t, nil)
	actx, _ := browserSetup(t)
	tab, problems := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	_, err := chromedp.Call(tab, page.AddScriptToEvaluateOnNewDocument,
		page.AddScriptToEvaluateOnNewDocumentParams{Source: `
		  Object.defineProperty(window, "localStorage", { get() {
		    throw new DOMException("blocked", "SecurityError"); } });`})
	if err != nil {
		t.Fatal(err)
	}
	err = chromedp.Do(tab, chromedp.EmulateViewport(1280, 900),
		chromedp.Navigate(srv.URL+"/issues"),
		chromedp.WaitVisible(chromedp.CSS("#issues-table tbody tr")))
	if err != nil {
		t.Fatal(err)
	}
	openViewOptions(t, tab, chromedp.SendKeys("[data-vo-save] input", "X"),
		chromedp.Click(`[data-vo-save] button`))
	got := evalString(t, tab, `document.querySelector(".vo-err").textContent +
	  "|" + KW.prefs.views().length`)
	if got != "Couldn't save: browser storage is full.|0" {
		t.Errorf("no storage: %q", got)
	}
	for _, p := range problems.take() {
		t.Error(p)
	}
}

// seedViews keeps two saved views in the browser and opens /issues.
func seedViews(t *testing.T, srv string, tab context.Context) {
	t.Helper()
	evalString(t, tab, `localStorage.setItem("kwatch.view", JSON.stringify({
	  views: [{ name: "Mine", query: "?status=active" },
	  { name: "Other view", query: "?status=resolved" }] })), ""`)
	goTo(t, tab, srv, "/issues")
}

// chipsVsSearch says where the view chips are against the search box:
// how many saved view chips, whether they show, "same row" or "own
// line", and whether the page scrolls sideways.
const chipsVsSearch = `(() => {
  const s = document.querySelector(".tbar .f-search").getBoundingClientRect();
  const c = document.querySelector(".tbar .qv-bar").getBoundingClientRect();
  const n = document.querySelectorAll(".qv-bar .qv-mine").length;
  const row = c.top < s.bottom && c.bottom > s.top;
  const wide = document.documentElement.scrollWidth - innerWidth;
  return [n, c.height > 0, row ? "same row" : c.top >= s.bottom ?
    "own line" : "above", wide > 0 ? "sideways" : "fits"].join("|");
})()`

// Saved views show in the toolbar without opening anything, at the end
// of the search row or on a line of their own (always on a phone), and
// the page never scrolls sideways.
func TestBrowserSavedViewsInTheToolbar(t *testing.T) {
	srv := listsServer(t, nil)
	for _, c := range []struct {
		w    int64
		want []string
	}{{2000, []string{"2|true|same row|fits"}},
		{1440, []string{"2|true|same row|fits", "2|true|own line|fits"}},
		{390, []string{"2|true|own line|fits"}}} {
		tab := pagingTab(t, srv, c.w, 900, "/issues", voReady)
		seedViews(t, srv.URL, tab)
		if got := evalString(t, tab, chipsVsSearch); !slices.Contains(
			c.want, got) {
			t.Errorf("%dpx: %q, want %q", c.w, got, c.want)
		}
	}
}

// View options is a popover button, not a <details>, holding every
// option; Escape closes it and gives the focus back, and so does a
// click outside.
func TestBrowserViewOptionsIsAPopover(t *testing.T) {
	srv := listsServer(t, nil)
	tab := pagingTab(t, srv, 1440, 900, "/issues", voReady)
	got := evalString(t, tab, `[document.querySelectorAll(
	  "[data-vopts] details, details[data-vopts], [data-vopts] summary").
	  length, document.querySelector("[data-vopts] > button").
	  getAttribute("aria-expanded")].join("|")`)
	if got != "0|false" {
		t.Fatalf("closed: %q", got)
	}
	openViewOptions(t, tab)
	got = evalString(t, tab, `["[data-vo-density]", "[data-vo-status]",
	  "[data-vo-sort]", "[data-vo-cols]", "[data-vo-save]",
	  "[data-vo-views]", "[data-vo-reset]"].map((s) => !!document.
	  querySelector(".vopts-pop " + s)).join() + "|" + document.
	  querySelector("[data-vopts] > button").getAttribute("aria-expanded")`)
	if got != "true,true,true,true,true,true,true|true" {
		t.Errorf("open: %q", got)
	}
	err := chromedp.Do(tab, chromedp.KeyEvent(kb.Escape),
		chromedp.Sleep(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	got = evalString(t, tab, `document.querySelector(".vopts-pop").hidden +
	  "|" + (document.activeElement === document.querySelector(
	  "[data-vopts] > button"))`)
	if got != "true|true" {
		t.Errorf("after Escape: %q", got)
	}
	openViewOptions(t, tab)
	err = chromedp.Do(tab, chromedp.MouseClickXY(700, 20),
		chromedp.Sleep(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if got := evalString(t, tab, `String(document.querySelector(
	  ".vopts-pop").hidden)`); got != "true" {
		t.Errorf("a click outside left it open")
	}
}
