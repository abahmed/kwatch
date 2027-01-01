package kube

import (
	"time"

	robfig "github.com/robfig/cron/v3"
	batchv1 "k8s.io/api/batch/v1"
)

// AttrNextRunLatest is the latest time the next run of a CronJob without
// spec.timeZone can be due, when its controller's zone is unclear and
// that is later than AttrNextRun. A run is late only after it.
const AttrNextRunLatest = "next.run.latest"

// The offsets a controller's zone can have from UTC: every quarter hour
// from UTC-12 to UTC+14.
const (
	zoneMin  = -12 * time.Hour
	zoneMax  = 14 * time.Hour
	zoneStep = 15 * time.Minute
)

// zonelessRuns returns the next run of a CronJob without spec.timeZone,
// from its last scheduled time (or creation), and the latest time that
// run can be due.
//
// The controller runs such a CronJob in its own process's zone, not in
// kwatch's: UTC on most clusters, the host's zone where the controller
// runs on the host, as some small distributions run it. The last
// scheduled time is a slot of the schedule in that zone, so the zones
// it is a slot in are the candidates; with no run yet, every zone is.
// The next run is read in UTC when UTC is a candidate, else in the
// fixed offset that starts it last. A zone whose clocks change before
// the next run starts it at another UTC time (an hour later the night
// clocks go back, a day later when the slot falls in the hour that
// clocks skip), so the zones of clockChangeZones are candidates too.
// The latest next run of all the candidates is when the run is due at
// the latest. A last time that is a slot in no zone, as with an @every
// schedule, gives the next run in UTC.
func zonelessRuns(
	schedule robfig.Schedule, cron *batchv1.CronJob,
) (next, latest time.Time) {
	ref, ran := cron.CreationTimestamp.UTC(), false
	if last := cron.Status.LastScheduleTime; last != nil {
		ref, ran = last.UTC(), true
	}
	utcFits := false
	for offset := zoneMin; offset <= zoneMax; offset += zoneStep {
		zone := time.FixedZone("", int(offset.Seconds()))
		if at, ok := runIn(schedule, ref.In(zone), ran); ok {
			utcFits = utcFits || offset == 0
			next = laterOf(next, at)
		}
	}
	latest = next
	for _, zone := range clockChangeZones() {
		if at, ok := runIn(schedule, ref.In(zone), ran); ok {
			latest = laterOf(latest, at)
		}
	}
	inUTC := schedule.Next(ref)
	switch {
	case latest.IsZero():
		return inUTC, inUTC
	case utcFits:
		return inUTC, latest
	case next.IsZero():
		return latest, latest
	}
	return next, latest
}

// runIn is the next run after the last one, read in that run's zone,
// when the last run is a slot of the schedule there or nothing has run
// yet.
func runIn(
	schedule robfig.Schedule, last time.Time, ran bool,
) (time.Time, bool) {
	if ran && !isScheduleSlot(schedule, last) {
		return time.Time{}, false
	}
	return schedule.Next(last).UTC(), true
}

// isScheduleSlot reports whether at is one of the schedule's times.
func isScheduleSlot(schedule robfig.Schedule, at time.Time) bool {
	return schedule.Next(at.Add(-time.Second)).Equal(at)
}
