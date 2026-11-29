//go:build browser

package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

// changingServer serves the dashboard with some /api/* paths answered
// by what answer(path) gives now, so a test can change an answer
// between reads.
func changingServer(
	t *testing.T, answer func(path string) any,
) *httptest.Server {
	t.Helper()
	inner := newTestServer(browserIssues()...).Handler()
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if v := answer(r.URL.Path); v != nil {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(v)
				return
			}
			inner.ServeHTTP(w, r)
		}))
	t.Cleanup(srv.Close)
	return srv
}

// The Overview's week line keeps its caveats: how many settled on
// their own and, when kwatch was not running all week, how many days
// the numbers are based on.
func TestBrowserWeekLineKeepsItsCaveats(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/overview": offOverview()})
	tab := pagingTab(t, srv, 1280, 900, "/", ".ov-weekline")
	got := evalString(t, tab,
		`document.querySelector(".ov-weekline").textContent`)
	for _, want := range []string{"settled on their own",
		"Based on 6 of 7 days", "The week in detail"} {
		if !strings.Contains(got, want) {
			t.Errorf("week line lacks %q: %q", want, got)
		}
	}
}

// Activity's week reads again with the other pages (a live change or
// its interval), as the Overview's did.
func TestBrowserActivityWeekRefreshes(t *testing.T) {
	var mu sync.Mutex
	opened := 10
	srv := changingServer(t, func(path string) any {
		if path != "/api/overview" {
			return nil
		}
		mu.Lock()
		defer mu.Unlock()
		ov := overviewAnswer(1, 0, 0, false)
		days := ov["insights"].(map[string]any)["days"].([]map[string]any)
		days[0]["opened"] = opened
		return ov
	})
	tab := pagingTab(t, srv, 1280, 900, "/activity", ".act-week .ov-stats")
	read := `document.querySelector(".act-week .ov-stat-n").textContent`
	before := evalString(t, tab, read)
	mu.Lock()
	opened = 40
	mu.Unlock()
	err := chromedp.Do(tab, jsDo(`KW.tryNow()`),
		chromedp.Sleep(800*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if after := evalString(t, tab, read); after == before {
		t.Errorf("the week did not read again: %s", after)
	}
}

// groupProbe: per group tbody, "level:th scope:rows"; then the focused
// row's ID.
const groupProbe = `[...document.querySelectorAll(
  "#issues-table tbody.it-gbody")].map((b) => b.dataset.group + ":" +
  b.rows[0].querySelector("th").scope + ":" + b.rows[0].textContent +
  ":" + b.querySelectorAll("tr[data-id]").length).join(",") + "|" +
  ((document.activeElement.closest("tr[data-id]") || {}).dataset || {}).id`

// The default order groups rows in one <tbody> per level with a
// rowgroup heading; an unknown level is "Other", never "Quiet"; a live
// refresh that changes a row's level moves it under its heading, the
// counts follow and its focus stays.
func TestBrowserIssueGroupsAreRowGroupsAndFollowLevels(t *testing.T) {
	var mu sync.Mutex
	lowered := false
	srv := changingServer(t, func(path string) any {
		if path != "/api/incidents" {
			return nil
		}
		mu.Lock()
		defer mu.Unlock()
		ans := groupedAnswer()
		ans["facets"].(map[string]any)["severity"] = map[string]any{
			"page": 3, "notify": 3, "digest": 1}
		items := ans["incidents"].([]any)
		items[7].(map[string]any)["severity"] = "unheard-of"
		if lowered {
			first := items[0].(map[string]any)
			first["severity"], first["rev"] = "digest", "lowered"
		}
		return ans
	})
	tab := pagingTab(t, srv, 1280, 900, "/issues", ".it-group")
	want := "page:rowgroup:Urgent (3):3,notify:rowgroup:Needs attention " +
		"(3):3,digest:rowgroup:Low (1):1,other:rowgroup:Other (1):1|"
	if got := evalString(t, tab, groupProbe); got != want+"undefined" {
		t.Errorf("groups: %q", got)
	}
	evalString(t, tab, `document.querySelector(
	  'tr[data-id="inc-000"] [data-rowlink]').focus(), ""`)
	mu.Lock()
	lowered = true
	mu.Unlock()
	err := chromedp.Do(tab, jsDo(`KW.tryNow()`),
		chromedp.Sleep(800*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	want = "page:rowgroup:Urgent (2):2,notify:rowgroup:Needs attention " +
		"(3):3,digest:rowgroup:Low (2):2,other:rowgroup:Other (1):1|inc-000"
	if got := evalString(t, tab, groupProbe); got != want {
		t.Errorf("after the level changed: %q, want %q", got, want)
	}
}

// The default view opens once a session: a later bare /issues keeps the
// columns and widths the reader set since, and a view without widths
// never wipes the widths dragged.
func TestBrowserDefaultViewOpensOncePerSession(t *testing.T) {
	srv := listsServer(t, nil)
	tab := pagingTab(t, srv, 1280, 900, "/issues?status=active", voReady)
	evalString(t, tab, `localStorage.setItem("kwatch.view", JSON.stringify({
	  cols: ["title", "where"], widths: { title: 333 },
	  views: [{ name: "D", query: "?status=active", isDefault: true,
	    cols: ["title", "ack"] }] })), ""`)
	state := `KW.prefs.columns().join(",") + "|" +
	  JSON.stringify(KW.prefs.widths())`
	goTo(t, tab, srv.URL, "/issues")
	if got := evalString(t, tab, state); got != `title,ack|{"title":333}` {
		t.Errorf("first visit: %q", got)
	}
	evalString(t, tab, `KW.prefs.setColumns(["title", "dur"]),
	  KW.prefs.setWidth("title", 222), ""`)
	goTo(t, tab, srv.URL, "/issues")
	if got := evalString(t, tab, state); got != `title,dur|{"title":222}` {
		t.Errorf("second visit: %q", got)
	}
}

// "Yesterday" is the calendar day before today in the reader's zone,
// also across a clock change (New York, the night after 8 March 2026,
// a 23-hour day).
func TestBrowserActivityYesterdayIsACalendarDay(t *testing.T) {
	ev := func(id, at string) map[string]any {
		return map[string]any{"id": id, "at": at, "kind": "new",
			"severity": "notify", "workload": "api",
			"title": "api in shop is not ready", "namespace": "shop"}
	}
	srv := listsServer(t, map[string]any{"/api/activity": map[string]any{
		"events": []any{ev("inc-a", "2026-03-08T15:00:00Z"),
			ev("inc-b", "2026-03-07T15:00:00Z")}, "total": 2,
		"kinds": map[string]int{"new": 2}, "untold": 0}})
	tab := pagingTab(t, srv, 1280, 900, "/activity?since=7d", ".act-row")
	_, err := chromedp.Call(tab, emulation.SetTimezoneOverride,
		emulation.SetTimezoneOverrideParams{TimezoneID: "America/New_York"})
	if err != nil {
		t.Fatal(err)
	}
	// The clock is pinned: the server's Date header would move a skew.
	err = chromedp.Do(tab, jsDo(`const at = Date.parse(
	  "2026-03-09T04:30:00Z"); KW.now = () => at;
	  KW.go("/activity?since=7d", true)`),
		chromedp.Sleep(800*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	got := evalString(t, tab, `[...document.querySelectorAll(
	  ".act-day h3")].map((h) => h.textContent).join(",")`)
	if got != "Yesterday,Sat 7 Mar" {
		t.Errorf("day headings: %q", got)
	}
}
