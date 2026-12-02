//go:build browser

package dashboard

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// Every command block on the issue page says which cluster it is for,
// once above a list of steps; an unnamed cluster links to naming it.
func TestBrowserCommandsNameTheCluster(t *testing.T) {
	srv := stubIssueServer(t, stubDetail())
	for _, w := range []int64{1280, 390} {
		text, done := polishPage(t, srv.URL, "/issues/stub-1#alerts",
			".ds-r-told .cmd", w)
		got := text(`(() => {
		  const cmds = [...document.querySelectorAll(".cmd-wrap")]
		    .filter((x) => x.offsetParent);
		  const ctx = cmds[0].querySelector(".cmd-ctx");
		  const link = ctx.querySelector("a");
		  return cmds.length + "|" + ctx.textContent + "|" +
		    (link ? link.getAttribute("href") : "") + "|" +
		    getComputedStyle(ctx).display; })()`)
		if !strings.Contains(got, "Run against this cluster — check "+
			"kubectl config current-context first.") ||
			!strings.Contains(got, "|/kwatch#setup|") ||
			strings.HasSuffix(got, "|none") {
			t.Errorf("%dpx: %q", w, got)
		}
		done()
	}
}

// The Issues table shows the gist of why under each title (the list's
// why, else the rest of the title; never the internal rootCause) and
// who acknowledged it, and has a "Not acknowledged" quick view.
func TestBrowserIssuesGistAckAndQuickView(t *testing.T) {
	ans := listAnswer(false)
	items := ans["incidents"].([]any)
	first := items[0].(map[string]any)
	first["title"] = "api in external-secrets is down: its database " +
		"refuses connections"
	first["ackedBy"] = "Deployment/external-secrets/api"
	second := items[1].(map[string]any)
	second["why"] = "ConfigMap api-config changed 2 minutes before"
	third := items[2].(map[string]any)
	third["rootCause"] = "service kyverno-svc (Missing) explains 4 failures"
	delete(third, "why")
	srv := listsServer(t, map[string]any{"/api/incidents": ans})
	for _, w := range []int64{1280, 390} {
		text, done := polishPage(t, srv.URL, "/issues", ".it-gist", w)
		got := text(`(() => {
		  const rows = [...document.querySelectorAll(
		    "#issues-table tbody tr[data-id]")];
		  const g = (r) => (r.querySelector(".it-gist") || {}).textContent;
		  if (rows[2].textContent.includes("explains")) return "internal";
		  const ack = rows[0].querySelector(".i-acked");
		  const qv = document.querySelector('[data-qv="unacked"]');
		  return g(rows[0]) + "|" + g(rows[1]) + "|" +
		    (ack ? ack.textContent : "") + "|" + (qv ? qv.textContent : "");
		})()`)
		want := "its database refuses connections|ConfigMap api-config " +
			"changed 2 minutes before|Acknowledged|Not acknowledged"
		if got != want {
			t.Errorf("%dpx: %q, want %q", w, got, want)
		}
		done()
	}
}

// The quick view picks urgent and needs-attention issues nobody
// acknowledged, across the whole active list.
func TestBrowserNotAcknowledgedQuickView(t *testing.T) {
	srv := listsServer(t, nil)
	tab := pagingTab(t, srv, 1280, 800, "/issues", "#issues-table tbody tr")
	err := chromedp.Do(tab, chromedp.Click(".ftoggle"),
		chromedp.Click(`[data-qv="unacked"]`),
		chromedp.Sleep(800*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	got := evalString(t, tab, `location.search`)
	for _, want := range []string{"severity=page", "severity=notify",
		"acked=false"} {
		if !strings.Contains(got, want) {
			t.Errorf("quick view: %q lacks %q", got, want)
		}
	}
	if strings.Contains(got, "bucket") {
		t.Errorf("quick view: %q narrows to a part of the list", got)
	}
}

// The active list has no tabs: with no filter it shows every active
// issue. Ongoing and Cleanup are quick views (a chip "Only: ..."), and
// old links with ?bucket= open as the matching filter, or every active
// issue for the old Needs attention and All active tabs.
func TestBrowserIssuesHaveNoBucketTabs(t *testing.T) {
	srv := listsServer(t, nil)
	rows := `document.querySelectorAll("#issues-table tbody tr[data-id]")
	  .length`
	for _, w := range []int64{1280, 390} {
		tab := pagingTab(t, srv, w, 800, "/issues", "#issues-table tbody tr")
		openViewsMenu(t, tab)
		all := evalString(t, tab, `String(`+rows+`) + "|" +
		  !!document.querySelector("[data-bucket], .bktabs") + "|" +
		  [...document.querySelectorAll("[data-qvm]")]
		    .map((b) => b.dataset.qvm).join(",")`)
		closeViewsMenu(t, tab)
		if !strings.HasPrefix(all, "40|false|") ||
			!strings.Contains(all, ",cleanup,resolved,ongoing,") {
			t.Errorf("%dpx plain list: %q", w, all)
		}
		for _, old := range []string{"attention", "all", "bogus"} {
			got := bucketLink(t, tab, srv.URL, old, "#issues-table tbody tr",
				`String(`+rows+`) + "|" + location.search`)
			if got != "40|?status=active" {
				t.Errorf("%dpx bucket=%s: %q", w, old, got)
			}
		}
		got := bucketLink(t, tab, srv.URL, "ongoing", "[data-empty] .nomatch",
			`location.search + "|" + document.querySelector(
			  '[data-qv="ongoing"]').getAttribute("aria-pressed") + "|" +
			  document.querySelector("[data-factive]").textContent`)
		if !strings.HasPrefix(got, "?status=active&bucket=ongoing|true|") ||
			!strings.Contains(got, "Only:Ongoing (over a day, unchanged)") {
			t.Errorf("%dpx bucket=ongoing: %q", w, got)
		}
		err := chromedp.Do(tab, chromedp.Click(".fpill"),
			chromedp.WaitVisible(chromedp.CSS("#issues-table tbody tr")))
		if err != nil {
			t.Fatal(err)
		}
		if got := evalString(t, tab, `location.search`); got !=
			"?status=active" {
			t.Errorf("%dpx chip removed: %q", w, got)
		}
	}
}

// bucketLink opens /issues with an old ?bucket= value, waits for ready
// and returns what script says.
func bucketLink(t *testing.T, tab context.Context, base, bucket, ready,
	script string) string {
	t.Helper()
	err := chromedp.Do(tab,
		chromedp.Navigate(base+"/issues?status=active&bucket="+bucket),
		chromedp.WaitVisible(chromedp.CSS(ready)),
		chromedp.Sleep(300*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	return evalString(t, tab, script)
}

// Why? states what kwatch's own check between two causes decided.
func TestBrowserWhySaysWhatTheCheckRuledOut(t *testing.T) {
	d := stubDetail()
	d["round"] = map[string]any{
		"check": map[string]any{"text": "kwatch checked: db resolves " +
			"from kwatch and accepts a connection from kwatch.",
			"cause": "external-endpoint//db:5432",
			"rival": "cluster-dns//cluster-dns"},
		"candidates": []any{
			map[string]any{"cause": "external-endpoint//db:5432",
				"state": "kept", "score": 80},
			map[string]any{"cause": "cluster-dns//cluster-dns",
				"state": "ruled out", "score": 60}}}
	srv := stubIssueServer(t, d)
	text, done := polishPage(t, srv.URL, "/issues/stub-1", ".ds-r-why", 1280)
	defer done()
	got := text(`document.querySelector(".ds-r-why dd").textContent`)
	if !strings.Contains(got, "Likely the external endpoint db:5432. "+
		"Cluster DNS is fine: db resolves from kwatch and accepts a "+
		"connection from kwatch.") {
		t.Errorf("Why? lacks the verdict: %q", got)
	}
}

// Notes about different objects that say the same thing are one row
// with a count, not one row each.
func TestBrowserTimelineGroupsTheSameNoteAcrossObjects(t *testing.T) {
	d := stubDetail()
	var tl []any
	for i, name := range []string{"alpha", "beta", "gamma"} {
		at := time.Now().Add(-time.Duration(10+i) * time.Minute)
		tl = append(tl, map[string]any{"kind": "note",
			"at": at.UTC().Format(time.RFC3339), "entity": "pod/shop/" + name,
			"text": "deletion of pod " + name + " is blocked by finalizers"})
	}
	d["timeline"] = tl
	srv := stubIssueServer(t, d)
	text, done := polishPage(t, srv.URL, "/issues/stub-1#timeline",
		"[data-timeline] li.ev", 1280)
	defer done()
	got := text(`[...document.querySelectorAll("[data-timeline] li.ev")]
	  .filter((li) => /blocked by finalizers/.test(li.textContent))
	  .map((li) => li.querySelector(".tx-text").textContent).join("\n")`)
	if strings.Count(got, "\n") != 0 || !strings.Contains(got, "3 times") {
		t.Errorf("the same note is not one row: %q", got)
	}
}
