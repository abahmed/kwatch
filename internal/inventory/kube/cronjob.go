package kube

import (
	"time"

	robfig "github.com/robfig/cron/v3"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// CronJobSchema describes CronJobs.
type CronJobSchema struct{}

// Kind implements Schema.
func (CronJobSchema) Kind() inventory.Kind { return KindCronJob }

// RelationTypes implements Schema.
func (CronJobSchema) RelationTypes() []inventory.RelationType {
	return []inventory.RelationType{inventory.References}
}

// Describe implements Schema.
func (CronJobSchema) Describe(obj any) (Description, bool) {
	cron, ok := obj.(*batchv1.CronJob)
	if !ok {
		return Description{}, false
	}
	attrs := map[string]inventory.Value{
		AttrSuspended: inventory.Bool(
			cron.Spec.Suspend != nil && *cron.Spec.Suspend),
		AttrActive: inventory.Number(float64(len(cron.Status.Active))),
	}
	template := &cron.Spec.JobTemplate.Spec.Template
	attrs[AttrTemplateHash] = inventory.Text(TemplateHash(template))
	setTemplateCalls(attrs, cron.Namespace, template)
	setQueueNames(attrs, templateQueueNames(template.Spec))
	if last := cron.Status.LastScheduleTime; last != nil {
		attrs[AttrLastSchedule] = inventory.Time(last.Time)
	}
	if last := cron.Status.LastSuccessfulTime; last != nil {
		attrs[AttrLastSuccess] = inventory.Time(last.Time)
	}
	if next, latest, ok := nextRun(cron); ok {
		attrs[AttrNextRun] = inventory.Time(next)
		if latest.After(next) {
			attrs[AttrNextRunLatest] = inventory.Time(latest)
		}
	}
	if problem := scheduleProblem(cron); problem != "" {
		attrs[AttrScheduleProblem] = inventory.Text(problem)
	}
	cronJobRuns(cron, attrs)
	rel := relations{}
	rel.add(inventory.References,
		templateReferences(cron.Namespace, template)...)
	rel.add(inventory.References, podClaims(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: cron.Namespace},
		Spec:       template.Spec,
	})...)
	return Description{
		ID: objectID(KindCronJob, cron), UID: string(cron.UID),
		Attributes: attrs, Relations: rel,
	}, true
}

// Diff implements Schema.
func (CronJobSchema) Diff(old, new any) []inventory.FieldChange {
	before, ok1 := old.(*batchv1.CronJob)
	after, ok2 := new.(*batchv1.CronJob)
	if !ok1 || !ok2 {
		return nil
	}
	fields := templateDiff(&before.Spec.JobTemplate.Spec.Template,
		&after.Spec.JobTemplate.Spec.Template)
	if before.Spec.Schedule != after.Spec.Schedule {
		fields = append(fields, inventory.FieldChange{
			Path: "spec.schedule", Before: before.Spec.Schedule,
			After: after.Spec.Schedule,
		})
	}
	return append(fields, boolChange("spec.suspend",
		before.Spec.Suspend != nil && *before.Spec.Suspend,
		after.Spec.Suspend != nil && *after.Spec.Suspend)...)
}

// HPASchema describes HorizontalPodAutoscalers.
type HPASchema struct{}

// Kind implements Schema.
func (HPASchema) Kind() inventory.Kind { return KindHPA }

// RelationTypes implements Schema.
func (HPASchema) RelationTypes() []inventory.RelationType {
	return []inventory.RelationType{inventory.Scales}
}

// Describe implements Schema.
func (HPASchema) Describe(obj any) (Description, bool) {
	hpa, ok := obj.(*autoscalingv2.HorizontalPodAutoscaler)
	if !ok {
		return Description{}, false
	}
	attrs := map[string]inventory.Value{
		AttrCurrentReplicas: number(hpa.Status.CurrentReplicas),
		AttrDesiredReplicas: number(hpa.Status.DesiredReplicas),
		AttrMaxReplicas:     number(hpa.Spec.MaxReplicas),
	}
	if hpa.Spec.MinReplicas != nil {
		attrs[AttrMinReplicas] = number(*hpa.Spec.MinReplicas)
	}
	conditions := make([]condition, 0, len(hpa.Status.Conditions))
	for _, c := range hpa.Status.Conditions {
		conditions = append(conditions, condition{
			Type: string(c.Type), Status: string(c.Status),
			Reason: c.Reason, Message: c.Message,
			Since: c.LastTransitionTime.Time,
		})
	}
	setConditions(attrs, conditions)
	rel := relations{}
	target := hpa.Spec.ScaleTargetRef
	rel.add(inventory.Scales, EntityFor(
		target.APIVersion, target.Kind, hpa.Namespace, target.Name))
	return Description{
		ID: objectID(KindHPA, hpa), UID: string(hpa.UID),
		Attributes: attrs, Relations: rel,
	}, true
}

// Diff implements Schema.
func (HPASchema) Diff(old, new any) []inventory.FieldChange {
	before, ok1 := old.(*autoscalingv2.HorizontalPodAutoscaler)
	after, ok2 := new.(*autoscalingv2.HorizontalPodAutoscaler)
	if !ok1 || !ok2 {
		return nil
	}
	var fields []inventory.FieldChange
	beforeMin := replicaText(before.Spec.MinReplicas)
	if afterMin := replicaText(after.Spec.MinReplicas); beforeMin != afterMin {
		fields = append(fields, inventory.FieldChange{
			Path: "spec.minReplicas", Before: beforeMin, After: afterMin,
		})
	}
	if before.Spec.MaxReplicas != after.Spec.MaxReplicas {
		fields = append(fields, inventory.FieldChange{
			Path:   "spec.maxReplicas",
			Before: replicaText(&before.Spec.MaxReplicas),
			After:  replicaText(&after.Spec.MaxReplicas),
		})
	}
	return append(fields, hpaTargetChanges(before, after)...)
}

// nextRun is when the CronJob should next start: the first schedule time
// after the last run (or creation), and the latest time that run can be
// due. A CronJob with spec.timeZone runs in that zone; one without it
// runs in its controller's zone, which zonelessRuns reads from the last
// run.
func nextRun(cron *batchv1.CronJob) (next, latest time.Time, ok bool) {
	schedule, err := robfig.ParseStandard(cron.Spec.Schedule)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	zone := cron.Spec.TimeZone
	if zone == nil || *zone == "" {
		next, latest = zonelessRuns(schedule, cron)
		return next, latest, true
	}
	ref := cron.CreationTimestamp.Time
	if last := cron.Status.LastScheduleTime; last != nil {
		ref = last.Time
	}
	if location, err := time.LoadLocation(*zone); err == nil {
		ref = ref.In(location)
	}
	next = schedule.Next(ref)
	return next, next, true
}

// Schedule problem codes match the reasons the CronJob controller uses in
// its events, so users can search for them.
const (
	ScheduleInvalid = "InvalidSchedule"
	ScheduleBadZone = "UnknownTimeZone"
	// ScheduleBadDeadline is a negative startingDeadlineSeconds: every
	// run is already past its deadline when it is due.
	ScheduleBadDeadline = "NegativeStartingDeadline"
	scheduleAllFine     = ""
)

// scheduleProblem reports why a CronJob can never run: a schedule that
// does not parse, a time zone that does not exist or a negative
// starting deadline.
func scheduleProblem(cron *batchv1.CronJob) string {
	if _, err := robfig.ParseStandard(cron.Spec.Schedule); err != nil {
		return ScheduleInvalid
	}
	if zone := cron.Spec.TimeZone; zone != nil && *zone != "" {
		if _, err := time.LoadLocation(*zone); err != nil {
			return ScheduleBadZone
		}
	}
	if d := cron.Spec.StartingDeadlineSeconds; d != nil && *d < 0 {
		return ScheduleBadDeadline
	}
	return scheduleAllFine
}
