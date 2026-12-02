//go:build browser

package dashboard

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// listItems are issues with long names, repeats and an old one, as a
// busy cluster has them.
func listItems(resolved bool) []any {
	var out []any
	for i := 0; i < 8; i++ {
		it := map[string]any{"id": fmt.Sprintf("inc-%03d", i),
			"title": "Mutating webhook actions-runner-controller-" +
				"mutating-webhook-configuration is failing",
			"severity": []string{"page", "notify", "digest"}[i%3],
			"state":    "open", "namespace": "external-secrets",
			"workload":     "external-secrets-cert-controller-69b44696db",
			"workloadKind": "deployment", "repeatCount": i % 3,
			"firstSeen": listAgo(time.Duration(i+1) * 7 * time.Hour),
			"lastSeen":  listAgo(time.Hour), "rev": fmt.Sprint(i)}
		if resolved && i%2 == 1 {
			it["state"] = "resolved"
			it["resolvedAt"] = listAgo(time.Hour)
			it["untold"] = true
		}
		out = append(out, it)
	}
	return out
}

func listAnswer(resolved bool) map[string]any {
	return map[string]any{"incidents": listItems(resolved), "total": 8,
		"page": 1, "pageSize": 50, "totalPages": 1,
		"facets": map[string]any{
			"severity":  map[string]any{"page": 3, "notify": 3, "digest": 2},
			"state":     map[string]any{"open": 8},
			"namespace": map[string]any{"external-secrets": 8},
			"kind":      map[string]any{"deployment": 8},
			"acked":     map[string]any{"false": 8},
			"stopped":   map[string]any{"false": 8}}}
}

// The Issues toolbar is one row (status, search, Filters) with the rest
// behind the button; Active has no empty Status column; a repeat reads
// "failed again 2 times".
func TestBrowserIssuesToolbarIsOneRow(t *testing.T) {
	actx, _ := browserSetup(t)
	srv := listsServer(t, map[string]any{
		"/api/incidents": listAnswer(false)})
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	err := chromedp.Do(tab, chromedp.EmulateViewport(1280, 800),
		chromedp.Navigate(srv.URL+"/issues"),
		chromedp.WaitVisible(chromedp.CSS("#issues-table tbody tr")))
	if err != nil {
		t.Fatal(err)
	}
	got, err := chromedp.Run(tab, chromedp.Evaluate[string](`(() => {
  const top = (s) => Math.round(document.querySelector(s).
    getBoundingClientRect().top / 8);
  const rows = new Set([top(".stsw"), top(".f-search"), top("[data-ftoggle]")]);
  const panel = getComputedStyle(
    document.querySelector("[data-fmore]")).display;
  // The alerts prompt, when shown, is a bar above the page: not counted.
  const ask = document.querySelector("[data-ntf-ask]");
  const table = Math.round(document.querySelector("#issues-table").
    getBoundingClientRect().top - (ask ? ask.offsetHeight + 12 : 0));
  return [rows.size, panel, table,
    document.querySelectorAll("th.c-status").length,
    document.querySelector("[data-ftoggle]").textContent,
    [...document.querySelectorAll(".i-rep")].map((e) => e.textContent).
      join(",")].join("|");
})()`))
	if err != nil {
		t.Fatal(err)
	}
	p := strings.Split(got, "|")
	if p[0] != "1" {
		t.Errorf("status, search and Filters are on %s rows", p[0])
	}
	if p[1] != "none" {
		t.Errorf("the other filters show before Filters is pressed")
	}
	var table int
	_, _ = fmt.Sscan(p[2], &table)
	if table > 180 {
		t.Errorf("the table starts %dpx down", table)
	}
	if p[3] != "0" {
		t.Errorf("Active has a Status column")
	}
	if p[4] != "Filters" {
		t.Errorf("button says %q", p[4])
	}
	if !strings.Contains(p[5], "failed again 2 times") ||
		strings.Contains(p[5], "×") {
		t.Errorf("repeats read %q", p[5])
	}
	// The button opens severity, quick views and the view buttons.
	opened, err := chromedp.Run(tab, chromedp.Evaluate[string](`(() => {
  document.querySelector("[data-ftoggle]").click();
  const p = document.querySelector("[data-fmore]");
  return getComputedStyle(p).display + "|" +
    !!p.querySelector(".fchip") + "|" + !!p.querySelector("[data-qv]") +
    "|" + !!p.querySelector("[data-vopts]");
})()`))
	if err != nil || opened != "flex|true|true|true" {
		t.Errorf("the panel is %q (%v)", opened, err)
	}
}

// On a phone the Issues list never scrolls sideways, on Active or All,
// and each issue is a compact card.
func TestBrowserIssuesPhoneCards(t *testing.T) {
	actx, _ := browserSetup(t)
	for _, status := range []string{"active", "all"} {
		srv := listsServer(t, map[string]any{
			"/api/incidents": listAnswer(status == "all")})
		tab, _ := browserTab(t, actx)
		signInBrowser(t, tab, srv.URL)
		err := chromedp.Do(tab, chromedp.EmulateViewport(390, 844),
			chromedp.Navigate(srv.URL+"/issues?status="+status),
			chromedp.WaitVisible(chromedp.CSS("#issues-table tbody tr")),
			chromedp.Sleep(500*time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		over, err := chromedp.Run(tab, chromedp.Evaluate[float64](
			overflowScript))
		if err != nil || over > 1 {
			t.Errorf("%s: scrolls sideways by %.0fpx (%v)", status, over, err)
		}
		tall, err := chromedp.Run(tab, chromedp.Evaluate[float64](`Math.max(
  ...[...document.querySelectorAll("#issues-table tbody tr")].
    map((r) => r.getBoundingClientRect().height))`))
		if err != nil || tall >= 175 {
			t.Errorf("%s: a card is %.0fpx tall (%v)", status, tall, err)
		}
	}
	// A short title and name: two lines, under 110px (a row with a cause
	// line is the one taller card; browser_gist_test.go checks it).
	srv := listsServer(t, nil)
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	err := chromedp.Do(tab, chromedp.EmulateViewport(390, 844),
		chromedp.Navigate(srv.URL+"/issues"),
		chromedp.WaitVisible(chromedp.CSS("#issues-table tbody tr")))
	if err != nil {
		t.Fatal(err)
	}
	tall, err := chromedp.Run(tab, chromedp.Evaluate[float64](`Math.max(
  ...[...document.querySelectorAll("#issues-table tbody tr")].
    filter((r) => !r.querySelector(".it-gist")).
    map((r) => r.getBoundingClientRect().height))`))
	if err != nil || tall >= 110 {
		t.Errorf("a card is %.0fpx tall (%v)", tall, err)
	}
}
