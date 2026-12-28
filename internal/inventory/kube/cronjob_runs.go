package kube

import (
	"time"

	robfig "github.com/robfig/cron/v3"
	batchv1 "k8s.io/api/batch/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// CronJob run-history attributes.
const (
	// AttrConcurrencyPolicy is spec.concurrencyPolicy (Allow by default).
	AttrConcurrencyPolicy = "concurrency.policy"
	// AttrRunsSinceSuccess counts the scheduled runs from the last
	// successful run (or creation) up to the last scheduled run.
	AttrRunsSinceSuccess = "runs.since.success"
	// AttrFirstUnsuccessfulRun is the first scheduled time after the
	// last success (or creation), once it has passed: until then
	// nothing had failed.
	AttrFirstUnsuccessfulRun = "runs.first.unsuccessful"
)

// maxCountedRuns bounds the schedule walk; a count this high already
// means the CronJob has not succeeded for a long time.
const maxCountedRuns = 100

func cronJobRuns(cron *batchv1.CronJob, attrs map[string]inventory.Value) {
	policy := cron.Spec.ConcurrencyPolicy
	if policy == "" {
		policy = batchv1.AllowConcurrent
	}
	attrs[AttrConcurrencyPolicy] = inventory.Text(string(policy))
	scheduleText(cron, attrs)
	runs, first, ok := runsSinceSuccess(cron)
	if ok {
		attrs[AttrRunsSinceSuccess] = inventory.Number(float64(runs))
	}
	if runs > 0 {
		attrs[AttrFirstUnsuccessfulRun] = inventory.Time(first)
	}
}

// runsSinceSuccess counts the schedule times after the last success (or
// creation) up to and including the last scheduled run, and returns the
// first of them.
func runsSinceSuccess(cron *batchv1.CronJob) (int, time.Time, bool) {
	last := cron.Status.LastScheduleTime
	if last == nil {
		return 0, time.Time{}, false
	}
	schedule, err := robfig.ParseStandard(cron.Spec.Schedule)
	if err != nil {
		return 0, time.Time{}, false
	}
	from := cron.CreationTimestamp.Time
	if success := cron.Status.LastSuccessfulTime; success != nil {
		from = success.Time
	}
	if zone := cron.Spec.TimeZone; zone != nil && *zone != "" {
		if location, err := time.LoadLocation(*zone); err == nil {
			from = from.In(location)
		}
	}
	runs, first := 0, schedule.Next(from)
	for at := first; !at.After(last.Time) &&
		runs < maxCountedRuns; at = schedule.Next(at) {
		runs++
	}
	return runs, first, true
}
