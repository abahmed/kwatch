//go:build browser

package dashboard

import (
	"testing"

	"github.com/abahmed/kwatch/internal/rootcause"
)

// browserGistCause is a cause with a long one-line summary, which the
// Issues table shows under the title.
func browserGistCause() *rootcause.CauseRecord {
	return &rootcause.CauseRecord{Summary: "The api pods cannot reach " +
		"their database: the db address in api-config stopped " +
		"resolving after the cluster DNS change, so every new " +
		"connection fails and the pods restart again and again"}
}

// A row shows one muted line of why under the title, cut to one line
// with "…" at every width: the list's why (the issue page's Why?
// answer), never the internal cause text the cause record carries
// (inc-003 has one, browserGistCause, and no plain why).
func TestBrowserIssuesCauseSecondLine(t *testing.T) {
	ans := listAnswer(false)
	items := ans["incidents"].([]any)
	items[0].(map[string]any)["why"] = "The api pods cannot reach " +
		"their database: the db address in api-config stopped " +
		"resolving after the cluster DNS change, so every new " +
		"connection fails."
	items[1].(map[string]any)["rootCause"] =
		browserGistCause().Summary
	srv := listsServer(t, map[string]any{"/api/incidents": ans})
	for _, px := range []int64{1280, 390} {
		text, done := polishPage(t, srv.URL, "/issues", ".it-gist", px)
		got := text(`(() => {
		  const rows = [...document.querySelectorAll(
		    "#issues-table tbody tr[data-id]")];
		  const g = rows[0].querySelector(".it-gist");
		  const cs = getComputedStyle(g);
		  const lines = Math.round(g.clientHeight /
		    parseFloat(cs.lineHeight));
		  return g.textContent.slice(0, 25) + "|" + lines + "|" +
		    (g.scrollWidth > g.clientWidth) + "|" +
		    rows[1].textContent.includes("cannot reach");
		})()`)
		if want := "The api pods cannot reach|1|true|false"; got != want {
			t.Errorf("%dpx: %q, want %q", px, got, want)
		}
		done()
	}
}
