//go:build browser

package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// The Overview says the week in one line, linking to Activity, where
// the whole week (its numbers, Day by day and the patterns) now is;
// the urgent count is the tile's alone.
func TestBrowserOverviewWeekIsOneLine(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/overview": overviewFull()})
	for _, w := range []int64{1440, 390} {
		tab := pagingTab(t, srv, w, 900, "/", ".ov-weekline")
		got := evalString(t, tab, `(() => {
		  const l = document.querySelector(".ov-weekline");
		  const a = l.querySelector("a");
		  return [l.textContent.startsWith("This week: "),
		    /\d+ alerted · \d+ resolved · \d+ /.test(l.textContent),
		    a.getAttribute("href"),
		    document.querySelectorAll(".ov-stats, .ov-week, " +
		      ".ov-more-urgent").length].join("|"); })()`)
		if got != "true|true|/activity#week|0" {
			t.Errorf("%dpx overview: %q", w, got)
		}
		err := chromedp.Do(tab, chromedp.Click(".ov-weekline a"),
			chromedp.WaitVisible(".act-week .ov-stats"),
			chromedp.Sleep(300*time.Millisecond))
		if err != nil {
			t.Fatalf("%dpx: the week on Activity: %v", w, err)
		}
		week := evalString(t, tab, `document.querySelector(".act-week")
		  .textContent`)
		for _, want := range []string{"This week", "Day by day"} {
			if !strings.Contains(week, want) {
				t.Errorf("%dpx: Activity's week lacks %q", w, want)
			}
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
