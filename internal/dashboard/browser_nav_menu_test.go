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

// menuState says whether the phone menu is open, what has the focus
// and whether the links show.
const menuState = `(() => {
  const b = document.querySelector("[data-menu-btn]");
  const a = document.activeElement;
  return [b.getAttribute("aria-expanded"),
    !!document.querySelector(".nav").getClientRects().length,
    a === b ? "button" : a.closest(".menu") ? "menu" : "elsewhere",
    a.textContent.trim().slice(0, 8)].join("|");
})()`

// key presses k and waits a moment.
func key(t *testing.T, tab context.Context, k string) {
	t.Helper()
	err := chromedp.Do(tab, chromedp.KeyEvent(k),
		chromedp.Sleep(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
}

// On a phone the header is one compact row and the Menu button opens
// a popover from the keyboard: focus goes to the first link, Tab
// stays inside, Escape closes and gives the focus back, a click
// outside or on a link closes it. The kwatch dot shows on the button.
func TestBrowserPhoneMenuKeyboard(t *testing.T) {
	srv := listsServer(t, nil)
	tab := pagingTab(t, srv, 390, 844, "/issues", "[data-menu-btn]")
	if got := evalString(t, tab, `Math.round(document.querySelector(
	  ".side").getBoundingClientRect().height) <= 64 ? "" : "tall"`); got != "" {
		t.Fatalf("the header is not one compact row")
	}
	if got := evalString(t, tab, menuState); got != "false|false|elsewhere|" &&
		got != "false|false|elsewhere|Active" {
		t.Logf("start: %q", got)
	}
	err := chromedp.Do(tab, chromedp.Focus("[data-menu-btn]"))
	if err != nil {
		t.Fatal(err)
	}
	key(t, tab, kb.Enter)
	if got := evalString(t, tab, menuState); got != "true|true|menu|Overview" {
		t.Errorf("after Enter: %q", got)
	}
	if got := evalString(t, tab, `document.querySelector(
	  ".nav a[data-nav=issues]").textContent.trim()`); got != "Issues40" &&
		got != "Issues 40" {
		t.Logf("issues link: %q", got)
	}
	for i := 0; i < 14; i++ {
		key(t, tab, kb.Tab)
	}
	got := evalString(t, tab, menuState)
	if !strings.HasPrefix(got, "true|true|menu|") {
		t.Errorf("after Tab x14 focus left the menu: %q", got)
	}
	key(t, tab, kb.Escape)
	got = evalString(t, tab, menuState)
	if !strings.HasPrefix(got, "false|false|button|") {
		t.Errorf("after Escape: %q", got)
	}
	menuClosesOnOutsideAndLink(t, tab)
}

func menuClosesOnOutsideAndLink(t *testing.T, tab context.Context) {
	t.Helper()
	open := chromedp.Click("[data-menu-btn]")
	err := chromedp.Do(tab, open, chromedp.Sleep(150*time.Millisecond),
		// A press outside the menu: on the page body, away from rows.
		jsDo(`document.body.dispatchEvent(new PointerEvent(
		  "pointerdown", {bubbles: true}))`),
		chromedp.Sleep(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	got := evalString(t, tab, menuState)
	if !strings.HasPrefix(got, "false|false|") {
		t.Errorf("after a click outside: %q", got)
	}
	err = chromedp.Do(tab, open, chromedp.Sleep(150*time.Millisecond),
		chromedp.Click(`.nav a[data-nav="activity"]`),
		chromedp.Sleep(500*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	got = evalString(t, tab, menuState+` + "|" + location.pathname`)
	if !strings.HasPrefix(got, "false|false|") ||
		!strings.HasSuffix(got, "|/activity") {
		t.Errorf("after choosing a link: %q", got)
	}
	evalString(t, tab, `KW.selfIssues = () => ["x"],
	  KW.selfDot(null, null), ""`)
	if got := evalString(t, tab, `String(document.querySelector(
	  "[data-menu-dot]").checkVisibility())`); got != "true" {
		t.Errorf("the dot is not on the Menu button: %q", got)
	}
}
