package kube_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// berlinZone loads Europe/Berlin, where daylight saving time begins on
// 29 March 2026 and ends on 25 October 2026.
func berlinZone(t *testing.T) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no zone data")
	}
	return zone
}

// A controller in New York ran "0 6 * * *" at 06:00 summer time (10:00
// UTC) the day before clocks go back on 1 November 2026. Its next run
// is at 06:00 winter time, 11:00 UTC: 10:00 UTC, read in the summer
// offset, is not the latest time it can be due.
func TestCronJobNextRunAcrossDaylightSavingEnd(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no zone data")
	}
	last := time.Date(2026, 10, 31, 6, 0, 0, 0, newYork)

	got := zoneCron("0 6 * * *", last)

	assert.Equal(t, time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC),
		got[kube.AttrNextRun], "the offset of the last run")
	require.Contains(t, got, kube.AttrNextRunLatest)
	assert.Equal(t, time.Date(2026, 11, 1, 11, 0, 0, 0, time.UTC),
		got[kube.AttrNextRunLatest])
}

// Every zone that fits counts. The same run at 06:00 in Berlin's summer
// offset (UTC+2) is due at 05:00 UTC in Berlin, and at 06:00 UTC in
// Antarctica/Troll, which is UTC+2 in summer and UTC in winter.
func TestCronJobNextRunWaitsForEveryFittingZone(t *testing.T) {
	last := time.Date(2026, 10, 24, 6, 0, 0, 0, berlinZone(t))

	got := zoneCron("0 6 * * *", last)

	assert.Equal(t, time.Date(2026, 10, 25, 4, 0, 0, 0, time.UTC),
		got[kube.AttrNextRun])
	assert.Equal(t, time.Date(2026, 10, 25, 6, 0, 0, 0, time.UTC),
		got[kube.AttrNextRunLatest])
}

// On a night with no clock change in any zone that fits, the run is due
// in the offset of the last run, no later.
func TestCronJobNextRunOnAnOrdinaryNight(t *testing.T) {
	last := time.Date(2026, 10, 20, 6, 0, 0, 0, berlinZone(t))

	got := zoneCron("0 6 * * *", last)

	assert.Equal(t, time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC),
		got[kube.AttrNextRun])
	assert.NotContains(t, got, kube.AttrNextRunLatest)
}

// "30 2 * * *" has no slot in Berlin the night clocks go forward: 02:30
// does not exist, and the controller's cron library goes on to the next
// day. The run is due no later than that.
func TestCronJobNextRunAcrossDaylightSavingStart(t *testing.T) {
	last := time.Date(2026, 3, 28, 2, 30, 0, 0, berlinZone(t))

	got := zoneCron("30 2 * * *", last)

	assert.Equal(t, time.Date(2026, 3, 29, 1, 30, 0, 0, time.UTC),
		got[kube.AttrNextRun])
	require.Contains(t, got, kube.AttrNextRunLatest)
	assert.Equal(t, time.Date(2026, 3, 30, 0, 30, 0, 0, time.UTC),
		got[kube.AttrNextRunLatest])
}
