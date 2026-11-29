//go:build browser

package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// On a wide screen the closed phone menu is the sidebar: Tab leaves
// it and Escape is not swallowed, since KW.popover traps and takes
// keys only while its panel is open.
func TestBrowserWideMenuDoesNotTrapKeys(t *testing.T) {
	srv := listsServer(t, nil)
	tab := pagingTab(t, srv, 1280, 800, "/issues", voReady)
	got := evalString(t, tab, `(() => {
	  const m = document.querySelector("[data-menu]");
	  const all = [...m.querySelectorAll("button, input, [tabindex]")]
	    .filter((e) => !e.disabled && e.tabIndex >= 0 &&
	      e.offsetParent !== null);
	  window.kwFirst = all[0];
	  window.kwEsc = "none";
	  document.addEventListener("keydown", (e) => {
	    if (e.key === "Escape") window.kwEsc = String(e.defaultPrevented);
	  });
	  all[all.length - 1].focus();
	  return m.hidden + "|" + all.length;
	})()`)
	if !strings.HasPrefix(got, "true|") || got == "true|0" {
		t.Fatalf("closed menu shown as the sidebar: %q", got)
	}
	key(t, tab, kb.Tab)
	if got := evalString(t, tab, `document.activeElement === kwFirst ?
	  "wrapped" : "left"`); got != "left" {
		t.Errorf("Tab from the sidebar's last control: %s", got)
	}
	evalString(t, tab, `kwFirst.focus(), ""`)
	key(t, tab, kb.Escape)
	if got := evalString(t, tab, `kwEsc`); got != "false" {
		t.Errorf("Escape in the closed menu: reached the page %q", got)
	}
}

// The phone menu's alerts switch repaints when the real switch says
// the browser answered, not after a fixed wait.
func TestBrowserPhoneMenuAlertsFollowTheRealSwitch(t *testing.T) {
	srv := listsServer(t, nil)
	tab := pagingTab(t, srv, 390, 844, "/issues", "[data-menu-btn]")
	err := chromedp.Do(tab, chromedp.Click("[data-menu-btn]"),
		chromedp.Sleep(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	before := evalString(t, tab,
		`document.querySelector("[data-mntf]").textContent`)
	evalString(t, tab, `document.querySelector("[data-ntf-toggle]")
	  .setAttribute("aria-pressed",
	    document.querySelector("[data-mntf]").textContent === "On" ?
	      "false" : "true"), ""`)
	after := evalString(t, tab,
		`document.querySelector("[data-mntf]").textContent`)
	if before == after {
		t.Errorf("the menu still says %q after the real switch changed",
			after)
	}
}

// A shell drawn again (signed out and back) adds no second listener
// for the phone width.
func TestBrowserPhoneMenuListensOnce(t *testing.T) {
	srv := listsServer(t, nil)
	actx, _ := browserSetup(t)
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	_, err := chromedp.Call(tab, page.AddScriptToEvaluateOnNewDocument,
		page.AddScriptToEvaluateOnNewDocumentParams{Source: `
		  window.kwPhone = 0;
		  const add = MediaQueryList.prototype.addEventListener;
		  MediaQueryList.prototype.addEventListener = function (t, f, o) {
		    if (this.media.includes("700px") && t === "change") kwPhone++;
		    return add.call(this, t, f, o);
		  };`})
	if err != nil {
		t.Fatal(err)
	}
	err = chromedp.Do(tab, chromedp.EmulateViewport(390, 844),
		chromedp.Navigate(srv.URL+"/issues"),
		chromedp.WaitVisible(chromedp.CSS("[data-menu-btn]")))
	if err != nil {
		t.Fatal(err)
	}
	first := evalString(t, tab, `String(kwPhone)`)
	err = chromedp.Do(tab, jsDo(`KW.go("/signin", true)`),
		chromedp.Sleep(300*time.Millisecond), jsDo(`KW.go("/issues")`),
		chromedp.WaitVisible(chromedp.CSS("[data-menu-btn]")),
		chromedp.Sleep(300*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if got := evalString(t, tab, `String(kwPhone)`); got != first {
		t.Errorf("phone listeners: %s, then %s after a new shell",
			first, got)
	}
}

// namesObject counts the workload's name only as the title names an
// object, never inside a word, another name or the namespace phrase.
func TestBrowserNamesObjectMatchesWholeNames(t *testing.T) {
	srv := listsServer(t, nil)
	tab := pagingTab(t, srv, 1280, 800, "/issues", voReady)
	got := evalString(t, tab, `(() => {
	  const n = (title, workload, more) => KW.listNotes.namesObject(
	    Object.assign({ title, workload, namespace: "shop" }, more));
	  const cases = [
	    [n("api in shop is not ready", "api"), true],
	    [n("Deployment api is failing", "api",
	      { workloadKind: "deployment" }), true],
	    [n("Deployment app-p in shop", "app-p"), true],
	    [n("rapid in shop is not ready", "api"), false],
	    [n("API server is unreachable", "api"), false],
	    [n("webhook hook in shop fails", "service-a"), false],
	    [n("worker in shop can't reach db", "db"), false],
	    [n("Deployment app-2 is failing", "app",
	      { workloadKind: "deployment" }), false],
	    [n("Deployment api.v2 is failing", "api",
	      { workloadKind: "deployment" }), false],
	    [n("worker in service-b is not ready", "service-b",
	      { namespace: "service-b" }), false],
	    [n("service-b in service-b is not ready", "service-b",
	      { namespace: "service-b" }), true]];
	  return cases.map((c, i) => c[0] === c[1] ? "" : i + ":" + c[0])
	    .filter(Boolean).join(",");
	})()`)
	if got != "" {
		t.Errorf("wrong answers (case:got): %s", got)
	}
}

// A resolve because the object was deleted while still failing is a
// warning on the timeline, not the green "done".
func TestBrowserRemovedResolveIsNotDone(t *testing.T) {
	d := stubDetail()
	tl := d["timeline"].([]map[string]any)
	d["timeline"] = append(tl, map[string]any{
		"at":   time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
		"kind": "resolved", "reason": "removed",
		"text": "resolved: removed"})
	srv := stubIssueServer(t, d)
	tab := pagingTab(t, srv, 1280, 800, "/issues/stub-1",
		"#tab-timeline")
	if err := chromedp.Do(tab, chromedp.Click("#tab-timeline"),
		chromedp.Sleep(200*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	got := evalString(t, tab, `[...document.querySelectorAll(
	  ".k-warn, .k-done")].filter((e) => e.textContent.includes(
	    "deleted while it was still failing")).map((e) =>
	      e.classList.contains("k-done") ? "done" : "warn").join(",")`)
	if got != "warn" {
		t.Errorf("removed resolve style: %q", got)
	}
}
