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

// zonelessCron is a CronJob without spec.timeZone that a controller in
// the host's zone last ran at last.
func zonelessCron(
	t *testing.T, schedule string, last time.Time,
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
	desc, ok := kube.CronJobSchema{}.Describe(cron)
	require.True(t, ok)
	m := newTestModel()
	id := newID(kube.KindCronJob, "default", "nightly")
	put(m, id, last.UTC(), desc.Attributes)
	return m, id
}

// The controller ran "0 3 * * *" at 03:00 in UTC+1; nine hours later
// its next run is still a day away, not late.
func TestScheduleZonelessCronJobInHostZone(t *testing.T) {
	plusOne := time.FixedZone("UTC+1", 3600)
	last := time.Date(2026, 12, 29, 3, 0, 0, 0, plusOne)
	m, id := zonelessCron(t, "0 3 * * *", last)

	quiet := evaluate(Schedule{}, m,
		time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC), id, nil)
	assert.Empty(t, quiet.Findings)

	due := time.Date(2026, 12, 30, 2, 0, 0, 0, time.UTC)
	late := evaluate(Schedule{}, m, due.Add(DefaultMissedRun), id, nil)
	require.Len(t, late.Findings, 1)
	assert.Equal(t, reasons.CronJobNotScheduled, late.Findings[0].Reason)
	assert.Equal(t, due, late.Findings[0].Since.UTC())
}

// When several zones fit the last run, a run is late only after the
// latest time any of them would start it.
func TestScheduleUnclearZoneWaitsForTheLatestRun(t *testing.T) {
	last := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	m, id := zonelessCron(t, "0 8-17 * * *", last)

	evening := evaluate(Schedule{}, m,
		time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC), id, nil)
	assert.Empty(t, evening.Findings)

	latest := time.Date(2026, 12, 30, 7, 0, 0, 0, time.UTC)
	late := evaluate(Schedule{}, m, latest.Add(DefaultMissedRun), id, nil)
	require.Len(t, late.Findings, 1)
	assert.Equal(t, latest, late.Findings[0].Since.UTC())
}
