package detectors

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// DefaultMissedRun is how late a scheduled run may start before it is
// considered missed.
const DefaultMissedRun = 5 * time.Minute

// Schedule detects CronJobs that missed a run, and suspended CronJobs and
// Jobs. Suspension is usually deliberate, so it is advisory context.
type Schedule struct{}

// Name implements detection.Detector.
func (Schedule) Name() string { return "schedule" }

// Kinds implements detection.Detector.
func (Schedule) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindCronJob, kube.KindJob}
}

// Detect implements detection.Detector.
func (Schedule) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	out := scheduleFindings(ctx, e)
	if e.ID.Kind != kube.KindCronJob {
		return out
	}
	if f, ok := repeatedFailure(ctx, e); ok {
		out = append(out, f)
	} else if f, ok := lastRunFailed(ctx, e); ok {
		out = append(out, f)
	}
	if f, ok := noRecentSuccess(e); ok && !hasReason(out,
		reasons.CronJobRepeatedFailure) {
		out = append(out, f)
	}
	return append(out, classReferences(ctx, e)...)
}

func scheduleFindings(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if flag(e, kube.AttrSuspended) {
		reason := reasons.JobSuspended
		if e.ID.Kind == kube.KindCronJob {
			reason = reasons.CronJobSuspended
		}
		// Suspension is a setting someone chose (a paused schedule, a
		// Job a queue has not admitted yet), not a failure: it is
		// context in the incident of a real failure, never a line of
		// its own.
		return []detection.Finding{{
			Reason: reason, Severity: detection.Info, Advisory: true,
			Since:   valueSince(e, kube.AttrSuspended),
			Summary: "Suspended; it does not run until resumed",
		}}
	}
	if found, ok := scheduleProblemFinding(e); ok {
		return []detection.Finding{found}
	}
	if e.ID.Kind != kube.KindCronJob {
		return nil
	}
	if found, ok := missedRuns(ctx, e); ok {
		return []detection.Finding{found}
	}
	// When the controller's zone is unclear, the run is due no later
	// than the latest time it can be due; it is late only after that.
	next := latest(timestamp(e, kube.AttrNextRun),
		timestamp(e, kube.AttrNextRunLatest))
	if next.IsZero() {
		return nil
	}
	deadline := next.Add(DefaultMissedRun)
	if ctx.Now.Before(deadline) {
		ctx.RecheckAfter(deadline.Sub(ctx.Now))
		return nil
	}
	// A run that did not start is read from a next-run time that only a
	// working watch moves on: a stale watch keeps what it had.
	if !ctx.Fresh(kube.KindCronJob) {
		ctx.RecheckAfter(DefaultMissedRun)
		return nil
	}
	if found, ok := blockedRun(ctx, e, next); ok {
		return []detection.Finding{found}
	}
	return []detection.Finding{{
		Reason: reasons.CronJobNotScheduled, Severity: detection.Warning,
		Since: next,
		Summary: "Scheduled run did not start (due " +
			dueAgo(e, ctx.Now.Sub(next)) + ")",
	}}
}

// dueAgo says how long ago a run that did not start was due. When the
// controller's zone is unclear, the run was due by the latest time a
// zone that fits starts it, or earlier, so the time is the least it
// can be.
func dueAgo(e inventory.Entity, late time.Duration) string {
	ago := format.Duration(late) + " ago"
	if timestamp(e, kube.AttrNextRunLatest).After(
		timestamp(e, kube.AttrNextRun)) {
		return "at least " + ago
	}
	return ago
}

// scheduleProblemSummaries explains each problem the inventory records.
var scheduleProblemSummaries = map[string]string{
	kube.ScheduleInvalid: "Schedule is not a valid cron expression; " +
		"the CronJob never runs",
	kube.ScheduleBadZone: "Time zone is unknown; the CronJob never runs",
	kube.ScheduleBadDeadline: "startingDeadlineSeconds is negative; " +
		"every run is past its deadline and the CronJob never runs",
}

func scheduleProblemFinding(e inventory.Entity) (detection.Finding, bool) {
	problem := text(e, kube.AttrScheduleProblem)
	summary, ok := scheduleProblemSummaries[problem]
	if !ok {
		return detection.Finding{}, false
	}
	return detection.Finding{
		Reason:   reasons.CronJobInvalidSchedule,
		Severity: detection.Warning, Since: valueSince(e, kube.AttrScheduleProblem),
		Summary:  summary,
		Evidence: []detection.Evidence{{Label: "problem", Value: problem}},
	}, true
}
