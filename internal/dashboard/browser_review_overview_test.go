//go:build browser

package dashboard

import (
	"testing"
	"time"
)

// With nothing active the releases card is as wide as the status tile,
// and the link follows it.
func TestBrowserOverviewAllClearReleasesFillTheRow(t *testing.T) {
	ans := overviewAnswer(0, 0, 0, true)
	ans["insights"].(map[string]any)["afterChange"] = nil
	srv := listsServer(t, map[string]any{"/api/overview": ans})
	tab := pagingTab(t, srv, 1440, 900, "/", ".ov-rel li")
	got := evalString(t, tab, `(() => {
	  const w = (s) => document.querySelector(s).getBoundingClientRect();
	  const calm = document.querySelector(".ov-calm");
	  const rel = document.querySelector(".ov-rel");
	  return [Math.abs(w(".ov-rel").width - w(".ov-status").width) <= 1,
	    !!(rel.compareDocumentPosition(calm) & 4), !calm.hidden,
	    calm.querySelector("a").getBoundingClientRect().height >= 40,
	  ].join("|");
	})()`)
	if got != "true|true|true|true" {
		t.Errorf("width|link after|link shown|tall link: %s", got)
	}
}

// The first-issues list never cuts a title line, leaves no hole above
// its footer and says how many issues there are while it scrolls.
func TestBrowserOverviewFirstListCutsNoTitle(t *testing.T) {
	for _, c := range []struct {
		w    int64
		rels int
	}{{1440, 0}, {1440, 2}, {1440, 9}, {375, 3}} {
		srv := listsServer(t, map[string]any{
			"/api/overview": fillAnswer(7, c.rels)})
		tab := pagingTab(t, srv, c.w, 900, "/", ".ov-look")
		time.Sleep(400 * time.Millisecond)
		got := evalString(t, tab, `(() => {
		  const box = document.querySelector(".ov-look-scroll");
		  const bottom = box.getBoundingClientRect().bottom;
		  const cut = [...box.querySelectorAll(".ov-title")].some((t) => {
		    const r = t.getBoundingClientRect();
		    const lh = parseFloat(getComputedStyle(t).lineHeight);
		    return r.top < bottom - 1 && r.top + lh > bottom + 1;
		  });
		  const end = document.querySelector(".ov-end");
		  return [cut ? "cut" : "whole",
		    end.getBoundingClientRect().top - bottom <= 16,
		    box.scrollHeight > box.clientHeight + 1 ?
		      end.textContent.startsWith("7 issues") : !end.hidden,
		  ].join("|");
		})()`)
		if got != "whole|true|true" {
			t.Errorf("%d wide, %d releases: %s", c.w, c.rels, got)
		}
	}
}
