package scenarios

import (
	"time"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// cronHostZoneClocksForward: a CronJob without spec.timeZone runs
// "30 2 * * *" in its controller's zone, Australia/Sydney (a controller
// that runs on the host). Clocks there go forward from 02:00 to 03:00
// on 4 October 2026, so that night has no 02:30, and the controller
// runs it next at 02:30 the night after: 23 hours after the usual time
// in UTC. Nothing is said for the run of the hour that does not exist.
func cronHostZoneClocksForward() scenario {
	return scenario{
		expect: expectation{
			Name: "cron-host-zone-clocks-forward",
			Description: "A CronJob without a time zone that its " +
				"controller runs at 02:30 in a zone whose clocks go " +
				"forward from 02:00 to 03:00 one night; it runs on " +
				"time every night, and after the night with no 02:30 " +
				"it runs the night after.",
			Quiet: true, Tail: duration(time.Hour),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			cron := scheduleCronJob(c, "batch", "nightly-report",
				"30 2 * * *")
			// 02:30 in UTC+10 is 16:30 UTC the day before.
			run := time.Date(2026, 9, 28, 16, 30, 0, 0, time.UTC)
			ranAt := metav1.NewTime(run)
			cron.Status.LastScheduleTime = &ranAt
			cron.Status.LastSuccessfulTime = &ranAt
			c.list(cron)
			for range 4 {
				run = run.Add(24 * time.Hour)
				cronRan(c, cron, run)
			}
			// Clocks go forward at 16:00 UTC on 3 October; the next
			// 02:30 is in UTC+11, at 15:30 UTC on 4 October.
			cronRan(c, cron, time.Date(2026, 10, 4, 15, 30, 0, 0, time.UTC))
		},
	}
}

// cronRan updates a CronJob whose controller started a run at "at", a
// second after it did. The run succeeds at once.
func cronRan(c *cluster, cron *batchv1.CronJob, at time.Time) {
	c.now = at.Add(time.Second)
	edited := last(c, cron)
	ranAt := metav1.NewTime(at)
	edited.Status.LastScheduleTime = &ranAt
	edited.Status.LastSuccessfulTime = &ranAt
	c.update(edited)
}
