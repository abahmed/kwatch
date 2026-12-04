//go:build browser

package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// The Overview shows the whole week (its numbers, Day by day and the
// patterns) under the issues and changes; Activity is the change feed
// alone.
func TestBrowserOverviewShowsTheWeek(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/overview": overviewFull()})
	for _, w := range []int64{1440, 390} {
		tab := pagingTab(t, srv, w, 900, "/", ".ov-week .ov-stats")
		week := evalString(t, tab, `document.querySelector(".ov-week")
		  .textContent`)
		for _, want := range []string{"This week (last 7 days)",
			"Day by day"} {
			if !strings.Contains(week, want) {
				t.Errorf("%dpx: the Overview's week lacks %q", w, want)
			}
		}
		err := chromedp.Do(tab, jsDo(`KW.go("/activity")`))
		if err == nil {
			_, err = chromedp.Run(tab, chromedp.Poll[bool](
				`location.pathname === "/activity" &&
				  document.querySelector("h1") !== null`,
				chromedp.WithPollingTimeout(10*time.Second)))
		}
		if err == nil {
			err = chromedp.Do(tab, chromedp.Sleep(500*time.Millisecond))
		}
		if err != nil {
			t.Fatalf("%dpx: Activity: %v", w, err)
		}
		if n := evalString(t, tab, `String(document.querySelectorAll(
		  ".ov-week, .ov-stats").length)`); n != "0" {
			t.Errorf("%dpx: Activity still shows the week (%s)", w, n)
		}
	}
}

// The issue page's header names the object once (the heading or the
// where line), What kwatch found is in Proof, not Summary, and a tab
// shows a count only above 1.
func TestBrowserIssuePageSaysEachThingOnce(t *testing.T) {
	ctx, srv := browserSetup(t)
	for _, w := range []int64{1440, 390} {
		tab, _ := browserTab(t, ctx)
		signInBrowser(t, tab, srv.URL)
		err := chromedp.Do(tab, chromedp.EmulateViewport(w, 900),
			chromedp.Navigate(srv.URL+"/issues/inc-002"),
			chromedp.WaitVisible("[data-ds-where]"),
			chromedp.Sleep(500*time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		got := evalString(t, tab, `(() => {
		  const h = document.querySelector("[data-title]").textContent;
		  const obj = document.querySelector("[data-ds-where] .ds-obj");
		  const name = "app-inc-002";
		  const twice = h.includes(name) && obj &&
		    obj.textContent.includes(name);
		  const rd = document.querySelector(".rd");
		  const where = rd ? rd.closest("[data-panel]").dataset.panel : "";
		  const badges = [...document.querySelectorAll(".d-badge")]
		    .filter((b) => !b.hidden).map((b) => +b.textContent);
		  return [!!twice, where, badges.every((n) => n > 1)].join("|");
		})()`)
		if got != "false|evidence|true" {
			t.Errorf("%dpx: %q, want object once, round in Proof, "+
				"no badge of 1", w, got)
		}
	}
}
