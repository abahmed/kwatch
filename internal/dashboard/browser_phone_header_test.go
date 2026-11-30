//go:build browser

package dashboard

import (
	"testing"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
)

// phoneHeaderProbe answers: the cluster name as shown, whether it shows
// whole (not cut), how many lines "No thanks" and "Turn on alerts"
// take, and whether the header row stays compact (64px at most).
const phoneHeaderProbe = `(() => {
  const n = document.querySelector("[data-cluster-name]");
  const whole = n.scrollHeight <= n.clientHeight + 1 &&
    n.scrollWidth <= n.clientWidth + 1;
  const lines = (el) => { const r = document.createRange();
    r.selectNodeContents(el);
    return new Set([...r.getClientRects()].map((x) => Math.round(x.top)))
      .size; };
  const no = document.querySelector("[data-ntf-ask-no]");
  const yes = document.querySelector(".ntf-ask-b .btn");
  const side = document.querySelector(".side").getBoundingClientRect();
  return [n.textContent, whole, lines(no), lines(yes),
    side.height <= 64].join("|");
})()`

// On a phone the header shows the cluster's name whole (wrapping, not
// cut), and the alerts bar's buttons each stay on one line.
func TestBrowserPhoneHeaderNameAndAlertButtons(t *testing.T) {
	srv := listsServer(t, nil)
	actx, _ := browserSetup(t)
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	if err := chromedp.Do(tab, chromedp.EmulateViewport(390, 844)); err != nil {
		t.Fatal(err)
	}
	permit(t, tab, srv.URL, "/", browser.PermissionSettingPrompt)
	got := evalString(t, tab, phoneHeaderProbe)
	if got != "unnamed cluster|true|1|1|true" {
		t.Errorf("name|whole|No thanks lines|Turn on lines|compact: %q",
			got)
	}
}
