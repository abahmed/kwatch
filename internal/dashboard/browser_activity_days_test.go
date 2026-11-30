//go:build browser

package dashboard

import (
	"strings"
	"testing"
	"time"
)

// daysActivity is an /api/activity answer with changes now, two, three
// and four days ago (two on the oldest day), and one last year.
func daysActivity() map[string]any {
	var evs []any
	for i, d := range []time.Duration{time.Minute, 50 * time.Hour,
		74 * time.Hour, 74*time.Hour + 5*time.Minute, 9000 * time.Hour} {
		evs = append(evs, map[string]any{"id": "inc-" + string(rune('a'+i)),
			"at": listAgo(d), "kind": "new", "severity": "notify",
			"workload": "api", "title": "api is not ready",
			"namespace": "shop"})
	}
	return map[string]any{"events": evs, "total": 5,
		"kinds": map[string]int{"new": 5}, "untold": 0}
}

// Activity groups rows under day headings (Today, then a date such as
// "Mon 23 Nov", plain headings inside the list), and each row shows
// the time, the exact date and time staying in its tooltip; only
// today's row adds how long ago ("1 min ago").
func TestBrowserActivityDayHeadings(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/activity": daysActivity()})
	for _, w := range []int64{1440, 390} {
		tab := pagingTab(t, srv, w, 900, "/activity?since=7d", ".act-row")
		got := evalString(t, tab, `(() => {
		  const heads = [...document.querySelectorAll(".act-list > li.act-day > h3")];
		  const times = [...document.querySelectorAll(".act-at > time")];
		  return JSON.stringify({
		    heads: heads.map((h) => h.textContent),
		    ok: times.every((x) => /^\d\d:\d\d$/.test(x.textContent) &&
		      /:\d\d /.test(x.title)),
		    ago: document.querySelectorAll(".act-ago").length,
		    firstIsHead: document.querySelector(".act-list > li")
		      .classList.contains("act-day")
		  });
		})()`)
		want := `{"heads":["Today","`
		if len(got) < len(want) || got[:len(want)] != want {
			t.Errorf("%dpx: headings: %s", w, got)
		}
		// The heading's text keeps clear of the card's top and left
		// border, as the rows' text does.
		gap := evalString(t, tab, `(() => {
		  const list = document.querySelector(".act-list")
		    .getBoundingClientRect();
		  const h = document.querySelector(".act-day > h3")
		    .getBoundingClientRect();
		  return [h.top - list.top >= 6, h.left - list.left >= 12].join()
		})()`)
		if gap != "true,true" {
			t.Errorf("%dpx: the day heading touches the card: %s", w, gap)
		}
		for _, bad := range []string{`"ok":false`, `"firstIsHead":false`,
			`"ago":0`, `"ago":2`} {
			if strings.Contains(got, bad) {
				t.Errorf("%dpx: %s in %s", w, bad, got)
			}
		}
	}
}
