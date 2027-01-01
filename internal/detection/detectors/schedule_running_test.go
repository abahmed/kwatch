package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// runningRunCron is a CronJob every 10 minutes (Allow,
// failedJobsHistoryLimit 1): the 23:50 run succeeded, 00:00 and 00:10
// failed, and the 00:20 run is still going. Only the newest failure
// and the success are kept as Jobs.
func runningRunCron(
	t *testing.T, base time.Time,
) (*inventory.Model, inventory.EntityID) {
	t.Helper()
	cronObj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "etl",
			CreationTimestamp: metav1.NewTime(base.Add(-48 * time.Hour))},
		Spec: batchv1.CronJobSpec{Schedule: "*/10 * * * *"},
		Status: batchv1.CronJobStatus{
			Active: []corev1.ObjectReference{{Name: "etl-0020"}},
			LastScheduleTime: &metav1.Time{
				Time: base.Add(20 * time.Minute)},
			LastSuccessfulTime: &metav1.Time{
				Time: base.Add(-8 * time.Minute)},
		},
	}
	desc, ok := kube.CronJobSchema{}.Describe(cronObj)
	require.True(t, ok)
	m := newTestModel()
	cron := newID(kube.KindCronJob, "ns", "etl")
	m.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: base.Add(20 * time.Minute), Entity: cron,
		Attributes: desc.Attributes})
	finishedRun(m, cron, "etl-2350", base.Add(-10*time.Minute), false)
	finishedRun(m, cron, "etl-0010", base.Add(10*time.Minute), true)
	running := newID(kube.KindJob, "ns", "etl-0020")
	put(m, running, base.Add(20*time.Minute), map[string]inventory.Value{
		kube.AttrStartTime: inventory.Time(base.Add(20 * time.Minute)),
		kube.AttrActive:    inventory.Number(1),
	})
	link(m, running, inventory.OwnedBy, cron)
	return m, cron
}

// A run that is still going has not failed: two failures and a running
// run are not "the last 3 scheduled runs failed".
func TestRepeatedFailureSkipsTheRunningRun(t *testing.T) {
	base := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	m, cron := runningRunCron(t, base)

	eval := evaluate(Schedule{}, m, base.Add(23*time.Minute), cron, nil)

	assert.False(t, hasReason(eval.Findings,
		reasons.CronJobRepeatedFailure), "%v", eval.Findings)
}

// Once that run fails too, the three failures in a row are reported.
func TestRepeatedFailureCountsTheRunOnceItFails(t *testing.T) {
	base := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	m, cron := runningRunCron(t, base)
	cronEntity, _ := m.Entity(cron)
	attrs := map[string]inventory.Value{}
	for key, attr := range cronEntity.Attributes {
		attrs[key] = attr.Value
	}
	attrs[kube.AttrActive] = inventory.Number(0)
	put(m, cron, base.Add(25*time.Minute), attrs)
	finishedRun(m, cron, "etl-0020", base.Add(20*time.Minute), true)

	eval := evaluate(Schedule{}, m, base.Add(26*time.Minute), cron, nil)

	require.True(t, hasReason(eval.Findings,
		reasons.CronJobRepeatedFailure), "%v", eval.Findings)
	for _, f := range eval.Findings {
		if f.Reason == reasons.CronJobRepeatedFailure {
			assert.Equal(t, "The last 3 scheduled runs failed", f.Summary)
		}
	}
}
