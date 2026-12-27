//go:build browser

package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// The week is one line on the Overview and the whole of it on Activity.
func TestBrowserOverviewShowsTheWeek(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/overview": overviewFull()})
	for _, w := range []int64{1440, 375} {
		tab := pagingTab(t, srv, w, 900, "/", ".ov-weekline")
		got := evalString(t, tab, `[document.querySelector(".ov-weekline").
		  textContent, document.querySelectorAll(".ov-week").length,
		  document.querySelector(".ov-weekline a").getAttribute("href")].
		  join("|")`)
		if !strings.HasPrefix(got, "This week: ") ||
			!strings.HasSuffix(got, "|0|/activity#week") {
			t.Errorf("%dpx: overview %q", w, got)
		}
		tab = pagingTab(t, srv, w, 900, "/activity", ".ov-week .ov-stats")
		week := evalString(t, tab, `document.querySelector(".ov-week")
		  .textContent`)
		for _, want := range []string{"This week (last 7 days)",
			"Day by day"} {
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
