//go:build browser

package dashboard

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

// KW.isYesterday, and so KW.rel's "yesterday at", is the calendar day
// before today in the reader's zone, also the morning after a 23-hour
// day (Berlin, 29 March 2026): a time two days back is not yesterday,
// and one on the short day is. In UTC, as the page can show times, it
// is the UTC day before (Saturday: Sunday is today there).
func TestBrowserIsYesterdayIsACalendarDayAfterAClockChange(t *testing.T) {
	srv := listsServer(t, map[string]any{"/api/activity": daysActivity()})
	tab := pagingTab(t, srv, 1280, 900, "/activity?since=7d", ".act-row")
	_, err := chromedp.Call(tab, emulation.SetTimezoneOverride,
		emulation.SetTimezoneOverrideParams{TimezoneID: "Europe/Berlin"})
	if err != nil {
		t.Fatal(err)
	}
	// Now is Mon 30 Mar 00:30 in Berlin; Sat 28 Mar 14:02 and Sun 29
	// Mar 14:02 are the times asked about.
	got := evalString(t, tab, `(() => {
	  const at = Date.parse("2026-03-29T22:30:00Z"), was = KW.utc;
	  const now = KW.now;
	  KW.now = () => at;
	  const sat = "2026-03-28T13:02:00Z", sun = "2026-03-29T12:02:00Z";
	  KW.utc = false;
	  const local = [KW.isYesterday(new Date(sat)),
	    KW.isYesterday(new Date(sun)), KW.rel(sat), KW.rel(sun)];
	  KW.utc = true;
	  const utc = [KW.isYesterday(new Date(sat)),
	    KW.isYesterday(new Date(sun))];
	  KW.utc = was;
	  KW.now = now;
	  return local.concat(utc).join("|");
	})()`)
	want := "false|true|28 Mar, 14:02|yesterday at 14:02|true|false"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
