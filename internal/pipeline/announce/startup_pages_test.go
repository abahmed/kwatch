package announce

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

// startupPageRun holds n page-tier announcements of one namespace in
// the startup summary, closes the summary and returns the pages sent
// before and after the close.
func startupPageRun(t *testing.T, n int) (during, after int) {
	t.Helper()
	var records []incident.Record
	for i := range n {
		records = append(records, pageRecord(fmt.Sprint("p", i), "shop"))
	}
	c, sent := foldHarness(records...)
	c.Startup.ColdStart = true
	c.Startup.AwaitSync = true
	ctx := context.Background()
	for i := range n {
		d := pageAnnouncement(fmt.Sprint("p", i), "shop")
		assert.True(t, c.holdStartup(ctx, foldNow, d))
	}
	during = pagesIn(*sent)
	c.finishStartup(ctx, foldNow)
	return during, pagesIn(*sent)
}

// A namespace outage found at start pages once, as one that forms
// while kwatch watches does: the summary does not page each member.
func TestStartupSummaryPagesAnOutageOnce(t *testing.T) {
	during, after := startupPageRun(t, outageIncidents)
	assert.Equal(t, 1, during, "the first member pages at once")
	assert.Equal(t, 1, after, "the others are covered by that page")
}

// Fewer incidents than an outage are separate problems: each pages.
func TestStartupSummaryPagesSeparateProblemsEach(t *testing.T) {
	during, after := startupPageRun(t, 2)
	assert.Equal(t, 1, during, "the second page waits for the verdict")
	assert.Equal(t, 2, after, "no outage: the second pages at close")
}
