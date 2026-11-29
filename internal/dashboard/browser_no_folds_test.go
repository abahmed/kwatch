//go:build browser

package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// foldsScript lists every <details> and <summary> in the page as
// "tag.class", visible or not, plus what each is inside.
const foldsScript = `[...document.querySelectorAll("details, summary")].
  map((e) => e.tagName.toLowerCase() + "." + e.className).join(",")`

// openTabsScript opens each tab of an issue page in turn and returns
// the folds found on every one, as "tab: folds".
const openTabsScript = `(async () => {
  const out = [];
  for (const b of document.querySelectorAll("[role=tab][data-tab]")) {
    b.click();
    await new Promise((r) => setTimeout(r, 150));
    const f = ` + foldsScript + `;
    if (f) out.push(b.dataset.tab + ": " + f);
  }
  return out.join(" | ");
})()`

// No page folds anything away: the main pages, every tab of an issue
// page and the settings page hold no <details> or <summary>. Anything
// that opens is a plain popover or a tab.
func TestBrowserNoFoldsAnywhere(t *testing.T) {
	ctx, srv := browserSetup(t)
	tab, _ := browserTab(t, ctx)
	signInBrowser(t, tab, srv.URL)
	for _, size := range browserSizes {
		err := chromedp.Do(tab, chromedp.EmulateViewport(size.w, size.h))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/", "/issues", "/activity",
			"/kwatch", "/settings", "/issues/inc-002"} {
			err := chromedp.Do(tab, chromedp.Navigate(srv.URL+path),
				chromedp.WaitVisible(chromedp.CSS("h1")),
				chromedp.Sleep(time.Second))
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			if got := evalString(t, tab, foldsScript); got != "" {
				t.Errorf("%s at %d: folds: %s", path, size.w, got)
			}
		}
		got := evalAwait(t, tab, openTabsScript)
		if strings.TrimSpace(got) != "" {
			t.Errorf("/issues/inc-002 at %d: folds in tabs: %s",
				size.w, got)
		}
	}
}

// The help beside the logo opens with "?", closes with Escape and gives
// the focus back; the search tips do the same from their button.
func TestBrowserHelpAndTipsArePlainPopovers(t *testing.T) {
	ctx, srv := browserSetup(t)
	tab, _ := browserTab(t, ctx)
	signInBrowser(t, tab, srv.URL)
	err := chromedp.Do(tab, chromedp.EmulateViewport(1280, 900),
		chromedp.Navigate(srv.URL+"/issues"),
		chromedp.WaitVisible(chromedp.CSS("h1")),
		chromedp.Sleep(time.Second),
		chromedp.KeyEvent("?"), chromedp.Sleep(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	state := `(() => { const b = document.querySelector(".legend-b");
	  return b.getAttribute("aria-expanded") + "|" +
	  document.querySelector(".legend-pop").hidden + "|" +
	  (document.activeElement === b); })()`
	if got := evalString(t, tab, state); got != "true|false|true" {
		t.Errorf("after ?: %q", got)
	}
	err = chromedp.Do(tab, chromedp.KeyEvent(kb.Escape),
		chromedp.Sleep(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if got := evalString(t, tab, state); got != "false|true|true" {
		t.Errorf("after Escape: %q", got)
	}
	got := evalString(t, tab, `(() => { document.querySelector(
	  ".ftoggle").click(); const b = document.querySelector(
	  "[data-shint] > button"); b.click(); const open =
	  !document.querySelector(".shint-pop").hidden; document.body.click();
	  return open + "|" + document.querySelector(".shint-pop").hidden; })()`)
	if got != "true|true" {
		t.Errorf("search tips open then close outside: %q", got)
	}
}
