package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// cronInZone is a CronJob last run at last, with spec.timeZone set to
// zone, or unset when zone is empty.
func cronInZone(
	t *testing.T, schedule, zone string, last time.Time,
) (*inventory.Model, inventory.EntityID) {
	t.Helper()
	cron := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{Name: "nightly", Namespace: "default",
			UID:               "u1",
			CreationTimestamp: metav1.NewTime(last.Add(-72 * time.Hour))},
		Spec: batchv1.CronJobSpec{Schedule: schedule},
		Status: batchv1.CronJobStatus{
			LastScheduleTime:   &metav1.Time{Time: last.UTC()},
			LastSuccessfulTime: &metav1.Time{Time: last.UTC()}},
	}
	if zone != "" {
		cron.Spec.TimeZone = &zone
	}
	desc, ok := kube.CronJobSchema{}.Describe(cron)
	require.True(t, ok)
	m := newTestModel()
	id := newID(kube.KindCronJob, "default", "nightly")
	put(m, id, last.UTC(), desc.Attributes)
	return m, id
}

// berlin loads Europe/Berlin, where daylight saving time begins on 29
// March 2026, or skips the test.
func berlin(t *testing.T) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no zone data")
	}
	return zone
}

// The night clocks go back in New York, 1 November 2026, a daily run
// at 06:00 starts at 11:00 UTC, an hour later than the day before.
// With or without spec.timeZone it is not late at 10:00 UTC; a run that
// does not come is reported once 06:00 winter time has passed. Without
// a zone it may have been due an hour earlier, in a zone whose clocks
// did not change, so it was due at least that long ago.
func TestScheduleRunOnTimeAcrossDaylightSavingEnd(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no zone data")
	}
	last := time.Date(2026, 10, 31, 6, 0, 0, 0, newYork)
	due := time.Date(2026, 11, 1, 11, 0, 0, 0, time.UTC)
	summaries := map[string]string{
		"":                 "Scheduled run did not start (due at least 5m ago)",
		"America/New_York": "Scheduled run did not start (due 5m ago)",
	}
	for zone, summary := range summaries {
		m, id := cronInZone(t, "0 6 * * *", zone, last)

		early := evaluate(Schedule{}, m,
			due.Add(-time.Hour+2*DefaultMissedRun), id, nil)
		assert.Empty(t, early.Findings, "zone %q", zone)

		late := evaluate(Schedule{}, m, due.Add(DefaultMissedRun), id, nil)
		require.Len(t, late.Findings, 1, "zone %q", zone)
		assert.Equal(t, reasons.CronJobNotScheduled,
			late.Findings[0].Reason)
		assert.Equal(t, due, late.Findings[0].Since.UTC())
		assert.Equal(t, summary, late.Findings[0].Summary)
	}
}

// The night clocks go forward, 02:30 does not exist in Berlin and the
// controller starts "30 2 * * *" next on the day after. The run of the
// missing hour is not reported as one that did not start.
func TestScheduleSkippedHourAtDaylightSavingStart(t *testing.T) {
	last := time.Date(2026, 3, 28, 2, 30, 0, 0, berlin(t))
	// 02:30 in the winter offset, which the night skips.
	skipped := time.Date(2026, 3, 29, 1, 30, 0, 0, time.UTC)
	next := time.Date(2026, 3, 30, 0, 30, 0, 0, time.UTC)
	for _, zone := range []string{"", "Europe/Berlin"} {
		m, id := cronInZone(t, "30 2 * * *", zone, last)

		night := evaluate(Schedule{}, m,
			skipped.Add(2*DefaultMissedRun), id, nil)
		assert.Empty(t, night.Findings, "zone %q", zone)

		late := evaluate(Schedule{}, m, next.Add(DefaultMissedRun), id, nil)
		require.Len(t, late.Findings, 1, "zone %q", zone)
		assert.Equal(t, next, late.Findings[0].Since.UTC())
	}
}
