//go:build browser

package dashboard

import (
	"fmt"
	"testing"
)

// groupedAnswer is a list answer in the server's default order of the
// Active list: urgent first, then needs attention, then low. One title
// does not name its object ("Leftovers of …") and one issue is still
// being confirmed, so nobody was told yet.
func groupedAnswer() map[string]any {
	ans := listAnswer(false)
	items := ans["incidents"].([]any)
	sevs := []string{"page", "page", "page", "notify", "notify",
		"notify", "digest", "digest"}
	for i, it := range items {
		m := it.(map[string]any)
		m["severity"] = sevs[i]
		m["workload"] = fmt.Sprintf("app-%d", i)
		m["title"] = fmt.Sprintf("Deployment app-%d is failing", i)
	}
	left := items[6].(map[string]any)
	left["title"] = "Leftovers of a removed controller"
	wait := items[3].(map[string]any)
	wait["state"], wait["untold"] = "settling", true
	return ans
}

// The default order groups the Active rows under plain level headings
// with the list's counts; each row says its level in words once (no
// Severity column), with "not told yet" while kwatch confirms it, and
// Where names the object only when the title does not.
func TestBrowserIssuesGroupUnderLevelHeadings(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/incidents": groupedAnswer()})
	for _, w := range []int64{1280, 390} {
		text, done := polishPage(t, srv.URL, "/issues", ".it-group", w)
		got := text(`(() => {
		  const heads = [...document.querySelectorAll(
		    "#issues-table tbody tr.it-group")].map((h) => h.textContent);
		  const rows = [...document.querySelectorAll(
		    "#issues-table tbody tr[data-id]")];
		  const sev = rows.map((r) => r.querySelectorAll(".i-sev").length);
		  const obj = (r) => !!r.querySelector(".c-where-obj");
		  return heads.join(",") + "|" +
		    document.querySelectorAll("th.c-sev, td.c-sev").length + "|" +
		    sev.every((n) => n === 1) + "|" +
		    rows[3].querySelector(".i-sev").textContent + "|" +
		    obj(rows[0]) + "|" + obj(rows[6]); })()`)
		want := "Urgent (3),Needs attention (3),Low (2)|0|true|" +
			"Needs attention · not told yet|false|true"
		if got != want {
			t.Errorf("%dpx: %q, want %q", w, got, want)
		}
		done()
	}
}

// Any other order keeps the flat list: no headings.
func TestBrowserIssuesFlatUnderAnotherSort(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/incidents": groupedAnswer()})
	text, done := polishPage(t, srv.URL, "/issues?sort=title",
		"#issues-table tbody tr[data-id]", 1280)
	defer done()
	got := text(`document.querySelectorAll(
	  "#issues-table tbody tr.it-group").length + "|" +
	  document.querySelectorAll("#issues-table tbody tr[data-id]").length`)
	if got != "0|8" {
		t.Errorf("got %q, want no headings over 8 rows", got)
	}
}
