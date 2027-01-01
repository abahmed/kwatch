package kube_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// zoneCron is a CronJob without spec.timeZone that the controller last
// ran at last.
func zoneCron(schedule string, last time.Time) map[string]time.Time {
	cron := cronJob("nightly")
	cron.Spec.Schedule = schedule
	cron.CreationTimestamp = metav1.NewTime(last.Add(-72 * time.Hour))
	at := metav1.NewTime(last)
	cron.Status.LastScheduleTime = &at
	desc, _ := kube.CronJobSchema{}.Describe(cron)
	out := map[string]time.Time{}
	for _, key := range []string{kube.AttrNextRun, kube.AttrNextRunLatest} {
		if value, ok := desc.Attributes[key]; ok {
			out[key] = value.AsTime().UTC()
		}
	}
	return out
}

// A controller in the host's zone ran "0 3 * * *" at 03:00 in UTC+1,
// which is 02:00 UTC: its next run is 02:00 UTC the next day, not
// 03:00 UTC the same day.
func TestCronJobNextRunFollowsTheControllerZone(t *testing.T) {
	berlin := time.FixedZone("UTC+1", 3600)
	last := time.Date(2026, 12, 29, 3, 0, 0, 0, berlin)

	got := zoneCron("0 3 * * *", last)

	want := time.Date(2026, 12, 30, 2, 0, 0, 0, time.UTC)
	assert.Equal(t, want, got[kube.AttrNextRun])
	_, unsure := got[kube.AttrNextRunLatest]
	assert.False(t, unsure, "only UTC+1 fits")
}

// A last run that is a slot in UTC keeps the next run in UTC.
func TestCronJobNextRunStaysInUTC(t *testing.T) {
	last := time.Date(2026, 12, 29, 3, 0, 0, 0, time.UTC)

	got := zoneCron("0 3 * * *", last)

	assert.Equal(t, last.Add(24*time.Hour), got[kube.AttrNextRun])
	_, unsure := got[kube.AttrNextRunLatest]
	assert.False(t, unsure)
}

// A last run that several zones fit: 16:00 UTC is a slot of
// "0 8-17 * * *" in UTC, whose next run is 17:00 UTC, and the day's last
// run in UTC+1, whose next run is tomorrow at 08:00 (07:00 UTC). The
// next run is read in UTC, and the run is due no later than 07:00 UTC.
func TestCronJobNextRunOfAnUnclearZone(t *testing.T) {
	last := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)

	got := zoneCron("0 8-17 * * *", last)

	assert.Equal(t, last.Add(time.Hour), got[kube.AttrNextRun],
		"UTC first")
	require.Contains(t, got, kube.AttrNextRunLatest)
	assert.Equal(t, time.Date(2026, 12, 30, 7, 0, 0, 0, time.UTC),
		got[kube.AttrNextRunLatest])
}

// A schedule with no zone in which the last run is a slot (an @every
// schedule) keeps the plain next run.
func TestCronJobNextRunOfAConstantDelay(t *testing.T) {
	last := time.Date(2026, 12, 29, 16, 7, 13, 0, time.UTC)

	got := zoneCron("@every 2h", last)

	assert.Equal(t, last.Add(2*time.Hour), got[kube.AttrNextRun])
	_, unsure := got[kube.AttrNextRunLatest]
	assert.False(t, unsure)
}
