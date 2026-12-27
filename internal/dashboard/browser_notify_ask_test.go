//go:build browser

package dashboard

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
)

// permit sets the notifications permission of base, then opens path
// again so notify.js reads it.
func permit(t *testing.T, tab context.Context, base, path string,
	setting browser.PermissionSetting) {
	t.Helper()
	if _, err := chromedp.CallBrowser(tab, browser.SetPermission,
		browser.SetPermissionParams{Origin: base,
			Permission: &browser.PermissionDescriptor{
				Name: "notifications"},
			Setting: setting}); err != nil {
		t.Fatal(err)
	}
	err := chromedp.Do(tab, chromedp.Navigate(base+path),
		chromedp.WaitVisible(chromedp.CSS("h1")),
		chromedp.Sleep(300*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
}

// askState: whether the prompt shows, the sidebar switch and what is
// kept, as "prompt|switch|stored".
const askState = `[!!document.querySelector("[data-ntf-ask]"),
  document.querySelector("[data-ntf-toggle]").getAttribute("aria-pressed"),
  localStorage.getItem("kwatch.notify")].join("|")`

// Until the reader chooses, browser alerts are wanted for Urgent and
// Needs attention: a browser that has not allowed them yet shows one
// prompt, and "No thanks" keeps them off for good.
func TestBrowserAlertsPromptOnceUntilChosen(t *testing.T) {
	srv := listsServer(t, nil)
	actx, _ := browserSetup(t)
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	permit(t, tab, srv.URL, "/", browser.PermissionSettingPrompt)
	got := evalString(t, tab, askState+` + "|" + document.querySelector(
	  "[data-ntf-ask]").textContent`)
	want := "true|false||Turn on alerts for Urgent and Needs attention " +
		"issuesAlerts for new issuesYou can change this any time in " +
		"Settings.Turn on alerts" +
		"No thanks"
	if got != want {
		t.Errorf("never chosen: %q, want %q", got, want)
	}
	err := chromedp.Do(tab, chromedp.Click("[data-ntf-ask-no]"),
		chromedp.Sleep(200*time.Millisecond),
		chromedp.Reload(), chromedp.WaitVisible(chromedp.CSS("h1")),
		chromedp.Sleep(300*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	got = evalString(t, tab, askState)
	if got != `false|false|{"enabled":false,"min":"notify",`+
		`"resolved":false,"whenOpen":false}` {
		t.Errorf("after No thanks: %q", got)
	}
}

// "Turn on alerts" asks the browser: allowed, alerts are on and kept;
// refused, the prompt says why and stays.
func TestBrowserAlertsPromptAsksTheBrowser(t *testing.T) {
	srv := listsServer(t, nil)
	actx, _ := browserSetup(t)
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	permit(t, tab, srv.URL, "/", browser.PermissionSettingPrompt)
	evalString(t, tab, `Notification.requestPermission = () =>
	  Promise.resolve("default"), ""`)
	err := chromedp.Do(tab, chromedp.Click("[data-ntf-ask-yes]"),
		chromedp.Sleep(200*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	got := evalString(t, tab, `document.querySelector(".ntf-ask-n")
	  .textContent + "|" + localStorage.getItem("kwatch.notify")`)
	if got != "Your browser didn't allow notifications. Try again and "+
		"choose Allow.|null" {
		t.Errorf("refused: %q", got)
	}
	evalString(t, tab, `Notification.requestPermission = () =>
	  Promise.resolve("granted"), ""`)
	err = chromedp.Do(tab, chromedp.Click("[data-ntf-ask-yes]"),
		chromedp.Sleep(200*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	got = evalString(t, tab, `!!document.querySelector("[data-ntf-ask]") +
	  "|" + JSON.parse(localStorage.getItem("kwatch.notify")).enabled`)
	if got != "false|true" {
		t.Errorf("allowed: %q", got)
	}
}

// A browser that already allows notifications has alerts on with no
// prompt until the reader chooses; an off they chose stays off.
func TestBrowserAlertsOnByDefaultWhenAllowed(t *testing.T) {
	srv := listsServer(t, nil)
	actx, _ := browserSetup(t)
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	permit(t, tab, srv.URL, "/", browser.PermissionSettingGranted)
	if got := evalString(t, tab, askState); got != "false|true|" {
		t.Errorf("allowed, never chosen: %q", got)
	}
	if got := evalAwait(t, tab, readsScript); got != "2|0|2" {
		t.Errorf("allowed, never chosen: reads %q, want 2|0|2", got)
	}
	evalString(t, tab, `localStorage.setItem("kwatch.notify",
	  JSON.stringify({ enabled: false })), ""`)
	permit(t, tab, srv.URL, "/", browser.PermissionSettingGranted)
	if got := evalString(t, tab, askState); got !=
		`false|false|{"enabled":false}` {
		t.Errorf("chose off: %q", got)
	}
	if got := evalAwait(t, tab, readsScript); got != "0|0|0" {
		t.Errorf("chose off: reads %q, want none", got)
	}
}

// overlapScript is "ok" when the prompt is above the page content
// and does not intersect it, "" when there is no
// prompt, else what overlaps.
const overlapScript = `(() => {
  const a = document.querySelector("[data-ntf-ask]");
  if (!a) return "";
  const r = a.getBoundingClientRect();
  const hit = (b) => r.left < b.right && b.left < r.right &&
    r.top < b.bottom && b.top < r.bottom;
  const bad = [document.querySelector("#main")].filter((e) =>
    e && hit(e.getBoundingClientRect()));
  return bad.length ? "overlaps " + bad.length : r.height > 0 ? "ok" :
    "empty";
})()`

// The prompt is a bar in the page flow, on the Overview: its box
// never meets the content, on a wide screen and on a phone, and
// it keeps its actions.
func TestBrowserAlertsPromptDoesNotCoverRows(t *testing.T) {
	srv := listsServer(t, nil)
	actx, _ := browserSetup(t)
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	for _, w := range []int64{1440, 390} {
		err := chromedp.Do(tab, chromedp.EmulateViewport(w, 844))
		if err != nil {
			t.Fatal(err)
		}
		permit(t, tab, srv.URL, "/", browser.PermissionSettingPrompt)
		got := evalString(t, tab, overlapScript+` + "|" + (
		  document.querySelector("[data-ntf-ask]").offsetHeight > 0) +
		  "|" + getComputedStyle(document.querySelector(
		  "[data-ntf-ask]")).position + "|" + document.documentElement.
		  scrollWidth + "|" + innerWidth`)
		parts := strings.Split(got, "|")
		if len(parts) != 5 || parts[0] != "ok" || parts[1] != "true" ||
			parts[2] != "static" || parts[3] != parts[4] {
			t.Errorf("width %d: %q", w, got)
		}
	}
}

// The prompt is offered on the Overview and Settings only.
func TestBrowserAlertsPromptNotOnIssues(t *testing.T) {
	srv := listsServer(t, nil)
	actx, _ := browserSetup(t)
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	for path, want := range map[string]string{"/": "true",
		"/settings": "true", "/issues": "false", "/activity": "false"} {
		permit(t, tab, srv.URL, path, browser.PermissionSettingPrompt)
		got := evalString(t, tab, `String([...document.querySelectorAll(
		  "[data-ntf-ask]")].some((b) => b.offsetHeight > 0))`)
		if got != want {
			t.Errorf("%s: prompt shown = %s, want %s", path, got, want)
		}
	}
}
