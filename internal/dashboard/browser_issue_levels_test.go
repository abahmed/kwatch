//go:build browser

package dashboard

import (
	"strings"
	"testing"
	"time"
)

// levelProbe answers, for the first issue row: whether the list has
// level headings, the row's level word (what a screen reader hears),
// whether it shows (wider than 1px), and on a phone whether the time
// starts with a dot and sits on the line of where the issue is.
const levelProbe = `(() => {
  const row = document.querySelector("#issues-table tr[data-id]");
  const sev = row.querySelector(".i-sev");
  const last = row.querySelector("td.c-last");
  const where = row.querySelector("td.c-where");
  const dot = getComputedStyle(last, "::before").content;
  const l = last.getBoundingClientRect(), w = where.getBoundingClientRect();
  const line = l.top < w.bottom && l.bottom > w.top;
  return [!!document.querySelector("tr.it-group"), sev.textContent,
    sev.getBoundingClientRect().width > 1, dot, line].join("|");
})()`

// Under a level heading the row does not repeat its level in words
// (the heading and the colour bar say it), but a screen reader still
// hears it; sorted, with no headings, the word shows. On a phone the
// card's last line reads "shop · for 60 days", a dot between parts.
func TestBrowserLevelWordOnlyWithoutHeading(t *testing.T) {
	srv := listsServer(t, nil)
	for _, c := range []struct {
		name, path string
		w          int64
		want       string
	}{
		{"grouped", "/issues", 1280, "true|Urgent|false|"},
		{"sorted", "/issues?status=active&sort=title", 1280,
			"false|Urgent|true|"},
		{"phone", "/issues", 390, `true|Urgent|false|"·"|true`},
		{"phone sorted", "/issues?status=active&sort=severity", 390,
			`false|Urgent|true|"·"|true`},
	} {
		t.Run(c.name, func(t *testing.T) {
			tab := pagingTab(t, srv, c.w, 900, c.path,
				"#issues-table tr[data-id]")
			got := evalString(t, tab, levelProbe)
			if len(got) < len(c.want) || got[:len(c.want)] != c.want {
				t.Errorf("headings|word|shown|dot|one line: %q, want %q",
					got, c.want)
			}
		})
	}
}

// The issue summary links to Proof once: Why's "See all proof →" when
// it shows (here: kwatch's own check between two causes), else the one
// after the first steps (an issue without fix steps), never both.
func TestBrowserSummaryLinksToProofOnce(t *testing.T) {
	withRound := stubDetail()
	delete(withRound, "fixSteps")
	delete(withRound, "release")
	withRound["round"] = map[string]any{
		"check": map[string]any{"text": "kwatch checked: db resolves " +
			"from kwatch and accepts a connection from kwatch.",
			"cause": "external-endpoint//db:5432",
			"rival": "cluster-dns//cluster-dns"},
		"candidates": []any{
			map[string]any{"cause": "external-endpoint//db:5432",
				"state": "kept", "score": 80},
			map[string]any{"cause": "cluster-dns//cluster-dns",
				"state": "ruled out", "score": 60}}}
	plain := stubDetail()
	delete(plain, "fixSteps")
	delete(plain, "release")
	delete(plain["summary"].(map[string]any), "proof")
	for name, d := range map[string]map[string]any{"why has it": withRound,
		"steps have it": plain} {
		srv := stubIssueServer(t, d)
		tab := pagingTab(t, srv, 1280, 900, "/issues/stub-1",
			".ds-r-next .ds-todo")
		time.Sleep(300 * time.Millisecond)
		got := evalString(t, tab, `[...document.querySelectorAll(
		  ".ds-proof-link")].map((b) => b.textContent).join("|")`)
		if strings.Count(got, "→") != 1 {
			t.Errorf("%s: links to Proof: %q, want one", name, got)
		}
	}
}
