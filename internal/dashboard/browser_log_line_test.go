//go:build browser

package dashboard

import (
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The picker never takes an info, debug or warning line as the error.
func TestBrowserBestLogLineSkipsQuietLevels(t *testing.T) {
	actx, _ := browserSetup(t)
	srv := stubIssueServer(t, stubDetail())
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	require.NoError(t, chromedp.Do(tab,
		chromedp.Navigate(srv.URL+"/issues/stub-1"),
		chromedp.WaitVisible(chromedp.CSS("h1"))))
	got, err := chromedp.Run(tab, chromedp.Evaluate[string](`[
		"[08:02:07 INF ] done Failed:0", "[DBG] timeout 5s", "WRN|refused",
		"[07:08:41 WRN [redacted]] Failed to determine a port",
		"2026-01-02 08:02:07 +00:00 [INF] error count 0",
		"level=warn msg=\"retry failed\"", "info: request timeout",
		"[notice] cannot resize"
	].map((l) => KW.bestLogLine([l])).join("") + "|" +
		KW.bestLogLine(["[08:00:00 ERR] boom failed",
			"[08:00:01 INF ] done Failed:0"])`))
	require.NoError(t, err)
	// "info:" is no level the server reads, so it stays.
	assert.Equal(t, "info: request timeout|[08:00:00 ERR] boom failed",
		got)
}

// A line marked error or fatal, in any of the forms the server reads,
// beats a line that only has an error word in it; a wrapped cause still
// beats both.
func TestBrowserBestLogLinePrefersErrorLevels(t *testing.T) {
	actx, _ := browserSetup(t)
	srv := stubIssueServer(t, stubDetail())
	tab, _ := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	require.NoError(t, chromedp.Do(tab,
		chromedp.Navigate(srv.URL+"/issues/stub-1"),
		chromedp.WaitVisible(chromedp.CSS("h1"))))
	got, err := chromedp.Run(tab, chromedp.Evaluate[string](`[
		"[08:00:00 ERR] connect to db-a lost",
		'{"level":"error","msg":"db-a down"}',
		"E0102 15:04:05.000000 1 sync.go:9] sync stopped",
		"CRITICAL: disk gone", "2026-01-02 08:00:00 [FTL] gave up",
		"level=fatal msg=\"no config\""
	].map((l) => KW.bestLogLine([l, "retry after timeout"])).join("|") +
		"#" + KW.bestLogLine(["[ERR] request failed",
			"---> System.Exception: connection refused",
			"retry after timeout"]) +
		"#" + KW.bestLogLine(["[ERR] 0 rows",
			"[08:00:01 INF ] request failed"])`))
	require.NoError(t, err)
	assert.Equal(t, "[08:00:00 ERR] connect to db-a lost|"+
		`{"level":"error","msg":"db-a down"}|`+
		"E0102 15:04:05.000000 1 sync.go:9] sync stopped|"+
		"CRITICAL: disk gone|2026-01-02 08:00:00 [FTL] gave up|"+
		`level=fatal msg="no config"`+
		"#System.Exception: connection refused#[ERR] 0 rows", got)
}
