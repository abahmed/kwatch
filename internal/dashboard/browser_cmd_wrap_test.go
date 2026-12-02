//go:build browser

package dashboard

import (
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// cmdCut lists the command boxes whose text is cut off: a box that
// must scroll sideways hides part of the command.
const cmdCut = `(() => [...document.querySelectorAll(".cmd code")].
  filter((c) => c.offsetParent && c.scrollWidth > c.clientWidth + 1).
  map((c) => c.textContent.slice(0, 40)).join(" | "))()`

// TestBrowserLongCommandWraps: a long fix-step command shows whole,
// wrapped in its box, at desktop and phone widths.
func TestBrowserLongCommandWraps(t *testing.T) {
	actx, srv := browserSetup(t)
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	for _, w := range []int64{1280, 390} {
		err := chromedp.Do(tab, chromedp.EmulateViewport(w, 800),
			chromedp.Navigate(srv.URL+"/issues/inc-002"),
			chromedp.WaitVisible(chromedp.CSS(".ds-todo .cmd code")),
			chromedp.Sleep(300*time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		if got := evalString(t, tab, cmdCut); got != "" {
			t.Errorf("%dpx: commands cut off: %s", w, got)
		}
	}
}
