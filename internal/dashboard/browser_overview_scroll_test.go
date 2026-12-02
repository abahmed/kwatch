//go:build browser

package dashboard

import (
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// lookScrollProbe answers, for the issues card's list: the rows shown,
// whether it scrolls, whether its height is that of five rows (plus at
// most lookfit.js's PEEK), its role, tabindex and label, and whether
// it or the page scrolls sideways.
const lookScrollProbe = `(() => {
  const box = document.querySelector(".ov-act .ov-look-scroll");
  const ul = box.querySelector(".ov-look");
  const rows = [...ul.children].filter((l) => !l.hidden);
  const five = rows[4].getBoundingClientRect().bottom -
    ul.getBoundingClientRect().top;
  const h = box.clientHeight;
  const sideways = box.scrollWidth > box.clientWidth ||
    document.documentElement.scrollWidth > innerWidth;
  return [rows.length, box.scrollHeight > h + 1,
    h >= five - 1 && h <= five + 25, box.getAttribute("role"),
    box.getAttribute("tabindex"), !!box.getAttribute("aria-label"),
    sideways ? "sideways" : "fits"].join("|");
})()`

// The issues card keeps about five rows of height: with the eight the
// server sends, the list scrolls inside it, never sideways, and is a
// labelled region the keyboard can focus and scroll. A live update
// keeps where it was scrolled to.
func TestBrowserOverviewLookScrollsInPlace(t *testing.T) {
	for _, c := range []struct {
		name string
		w    int64
		rels int
	}{{"wide", 1440, 7}, {"alone", 1440, 0}, {"phone", 390, 9}} {
		t.Run(c.name, func(t *testing.T) {
			ans := fillAnswer(8, c.rels)
			for _, it := range ans["lookFirst"].([]any) {
				it.(map[string]any)["why"] = "Its image is not built " +
					"for this node's CPU."
			}
			srv := listsServer(t, map[string]any{"/api/overview": ans})
			tab := pagingTab(t, srv, c.w, 900, "/", ".ov-look")
			time.Sleep(400 * time.Millisecond)
			want := "8|true|true|region|0|true|fits"
			if got := evalString(t, tab, lookScrollProbe); got != want {
				t.Fatalf("list: %q, want %q", got, want)
			}
			err := chromedp.Do(tab, chromedp.Focus(".ov-look-scroll"),
				chromedp.KeyEvent(kb.End),
				chromedp.Sleep(300*time.Millisecond))
			if err != nil {
				t.Fatal(err)
			}
			got := evalString(t, tab, `(() => {
			  const box = document.querySelector(".ov-look-scroll");
			  const at = box.scrollTop;
			  box.querySelector(".ov-look").dataset.old = "1";
			  document.dispatchEvent(new Event("kw:conn"));
			  const now = document.querySelector(".ov-look-scroll");
			  return [at > 0, now.scrollTop === at,
			    !now.querySelector("[data-old]")].join("|");
			})()`)
			if got != "true|true|true" {
				t.Errorf("scrolled by keys|kept|redrawn: %q", got)
			}
			// Bounded: the card fits in the window, unless it stretches
			// to a taller Bad releases card beside it.
			if h := evalString(t, tab, `(() => {
			  const h = (s) => { const e = document.querySelector(s);
			    return e && !e.hidden ? e.getBoundingClientRect().height :
			      0; };
			  return String(h(".ov-main > .ov-act") <= Math.max(
			    innerHeight - 1, h(".ov-pair > .ov-rel")));
			})()`); h != "true" {
				t.Errorf("the card is taller than the window")
			}
		})
	}
}
