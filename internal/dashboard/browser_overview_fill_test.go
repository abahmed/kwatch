//go:build browser

package dashboard

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fillAnswer is the full Overview with n active issues and bad
// releases that make the right card tall (none when rels is 0).
func fillAnswer(n, rels int) map[string]any {
	ov := overviewFull()
	var look []any
	for i := 0; i < n; i++ {
		look = append(look, map[string]any{"id": "inc-" + strconv.Itoa(i),
			"title": "api" + strconv.Itoa(i) + " in shop can't run: " +
				"its image is not built for this node's CPU",
			"namespace": "shop", "kind": "deployment",
			"name": "api" + strconv.Itoa(i), "severity": "notify",
			"state": "open", "since": listAgo(time.Duration(i+1) * time.Hour)})
	}
	ov["lookFirst"] = look
	if counts := ov["counts"].(map[string]any); n > 6 {
		// The counts are 2 urgent, 3 attention and 1 low: keep their
		// total at least the rows, as the server always does.
		counts["attention"] = n - 3
	}
	r := ov["releases"].(map[string]any)
	if rels == 0 {
		r["wrong"], r["bad"] = []any{}, 0
		ov["insights"].(map[string]any)["afterChange"] = nil
		return ov
	}
	var wrong []any
	for i := 0; i < rels; i++ {
		wrong = append(wrong, map[string]any{"name": "svc" + strconv.Itoa(i),
			"namespace": "shop", "kind": "deployment",
			"at": listAgo(time.Duration(i+1) * time.Hour), "verdict": "down"})
	}
	r["wrong"], r["bad"] = wrong, rels
	return ov
}

// fillProbe answers: shown rows, whether the end line shows, the empty
// space under the last shown row inside the issues card, and the
// bottom edges of the two cards.
const fillProbe = `(() => {
  const card = document.querySelector(".ov-pair > .ov-main > .ov-act");
  const rows = [...card.querySelectorAll(".ov-look > li")]
    .filter((l) => !l.hidden);
  const end = card.querySelector(".ov-end");
  const shown = end && !end.hidden;
  const last = shown ? end : rows[rows.length - 1];
  const rel = document.querySelector(".ov-pair > .ov-rel");
  return [rows.length, shown ? 1 : 0, Math.round(
    card.getBoundingClientRect().bottom - last.getBoundingClientRect().bottom),
    Math.round(card.getBoundingClientRect().bottom),
    rel && !rel.hidden ? Math.round(rel.getBoundingClientRect().bottom) : 0,
  ].join("|")
})()`

// The issues card shows every row the server sent at every width,
// each with its why line, and a line under them: how many there are
// while the list scrolls, else that it is all of them.
func TestBrowserOverviewLookShowsEveryRow(t *testing.T) {
	cases := []struct {
		name      string
		w         int64
		n, rels   int
		rows, end int
	}{
		{"one-issue", 1440, 1, 9, 1, 1},
		{"many", 1440, 8, 7, 8, 0},
		{"many-wide", 2000, 8, 7, 8, 1},
		{"none-bad", 1440, 8, 0, 8, 1},
		{"phone", 390, 8, 9, 8, 1},
		{"six", 1440, 6, 7, 6, 1},
		{"phone-one", 390, 1, 9, 1, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ans := fillAnswer(c.n, c.rels)
			for _, it := range ans["lookFirst"].([]any) {
				it.(map[string]any)["why"] = "Its image is not built " +
					"for this node's CPU."
			}
			srv := listsServer(t, map[string]any{"/api/overview": ans})
			tab := pagingTab(t, srv, c.w, 900, "/", ".ov-look")
			time.Sleep(400 * time.Millisecond)
			got := strings.Split(evalString(t, tab, fillProbe), "|")
			want := fmt.Sprintf("%d|%d", c.rows, c.end)
			if got[0]+"|"+got[1] != want {
				t.Errorf("rows|end %v, want %s", got, want)
			}
			whys := evalString(t, tab, `[...document.querySelectorAll(
			  ".ov-look > li:not([hidden]) .ov-gist")].filter((g) =>
			  g.textContent.startsWith("Its image")).length + ""`)
			if whys != fmt.Sprint(c.rows) {
				t.Errorf("%s rows with their why, want %d", whys, c.rows)
			}
			if dir := os.Getenv("KW_SHOTS"); dir != "" {
				save(t, tab, filepath.Join(dir, fmt.Sprintf(
					"look-%s-%d.png", c.name, c.w)), true)
			}
		})
	}
}

// The first list follows the card beside it when that card gets
// shorter or taller by itself, as it does when a font arrives late.
// The first step fits it to a tall card through a window resize.
func TestBrowserOverviewLookFollowsTheCardBesideIt(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/overview": fillAnswer(8, 7)})
	tab := pagingTab(t, srv, 2000, 900, "/", ".ov-look")
	const resize = `window.dispatchEvent(new Event("resize"));`
	for _, step := range []struct{ name, pad, then, want string }{
		{"tall", "60px", resize, "8|0"},
		{"shorter", "", "", "8|1"},
		{"taller", "60px", "", "8|0"},
	} {
		evalString(t, tab, `(() => {
		  document.querySelectorAll(".ov-rel-list > li").forEach((li) => {
		    li.style.paddingBottom = "`+step.pad+`"; });
		  `+step.then+`
		  return "";
		})()`)
		time.Sleep(400 * time.Millisecond)
		got := strings.Split(evalString(t, tab, fillProbe), "|")
		if got[0]+"|"+got[1] != step.want {
			t.Errorf("%s: rows|end %v, want %s", step.name, got, step.want)
		}
	}
}
