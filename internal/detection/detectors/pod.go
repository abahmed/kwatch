package detectors

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// PodThresholds bounds how long a pod may stay in a state before it is a
// finding. Zero values take the defaults.
type PodThresholds struct {
	NotReady    time.Duration
	Pending     time.Duration
	Terminating time.Duration
}

// Default pod thresholds.
const (
	DefaultNotReady    = 3 * time.Minute
	DefaultPending     = 2 * time.Minute
	DefaultTerminating = 10 * time.Minute
	maxStartupBudget   = 15 * time.Minute
)

// gatedPendingFactor stretches the pending threshold for a pod held by
// scheduling gates. A gate is held on purpose by the controller that
// added it, often while it waits for capacity or quota, so only a gate
// held three times as long as an ordinary pending pod looks forgotten.
const gatedPendingFactor = 3

// startedPendingFactor stretches the pending threshold for a pod that is
// scheduled but has not started. Its container findings already report
// image and configuration problems, so the pod itself only reports a
// wait one and a half times as long as an ordinary pending pod.
const startedPendingFactor = 1.5

// Pod detects pod-level failures: unschedulable, evicted, failed, stuck
// terminating, and not ready for longer than the pod's own startup budget.
type Pod struct {
	thresholds PodThresholds
}

// NewPod builds the pod detector.
func NewPod(thresholds PodThresholds) Pod {
	if thresholds.NotReady <= 0 {
		thresholds.NotReady = DefaultNotReady
	}
	if thresholds.Pending <= 0 {
		thresholds.Pending = DefaultPending
	}
	if thresholds.Terminating <= 0 {
		thresholds.Terminating = DefaultTerminating
	}
	return Pod{thresholds: thresholds}
}

// Name implements detection.Detector.
func (Pod) Name() string { return "pod" }

// Kinds implements detection.Detector.
func (Pod) Kinds() []inventory.Kind { return []inventory.Kind{kube.KindPod} }

// Detect implements detection.Detector.
func (d Pod) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	out := append(append(append(d.detect(ctx, e),
		preemptedFindings(ctx, e)...), graceKillFindings(ctx, e)...),
		nameTakenFindings(ctx, e)...)
	if f, ok := unownedBlocksDrain(ctx, e); ok {
		out = append(out, f)
	}
	return withPodCause(ctx, e, out)
}

func (d Pod) detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if flag(e, kube.AttrDeleting) {
		out := append(d.terminating(ctx, e), preemptionFindings(ctx, e)...)
		if text(e, kube.AttrReason) == nodeLostReason {
			// The node controller marked the pod lost: its node
			// stopped reporting. That is known now, not after the
			// pod has outlived its grace period.
			out = append(out, unknownState(valueSince(e, kube.AttrReason)))
		}
		return out
	}
	switch text(e, kube.AttrPhase) {
	case "Pending":
		return withPendingBaseline(ctx, e, d.pending(ctx, e))
	case "Failed":
		if ownerJobComplete(ctx, e) {
			return nil
		}
		return failed(ctx, e)
	case "Succeeded":
		return evictedClean(ctx, e)
	case "Running":
		return append(d.notReady(ctx, e), conditionFindings(ctx, e)...)
	case "Unknown":
		return []detection.Finding{unknownState(valueSince(e, kube.AttrPhase))}
	default:
		return nil
	}
}

// nodeLostReason is the status reason the node controller gives a pod
// whose node stopped reporting.
const nodeLostReason = "NodeLost"

// unknownState is the finding for a pod whose node stopped reporting.
func unknownState(since time.Time) detection.Finding {
	return detection.Finding{
		Reason:   reasons.PodStatusUnknown,
		Severity: detection.Warning,
		Since:    since,
		Summary:  "Pod state is unknown: its node stopped reporting",
	}
}

func (d Pod) terminating(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	requested, deadline := deletionTimes(e)
	if !sustained(ctx, "pod-terminating", deadline, d.thresholds.Terminating) {
		return nil
	}
	return []detection.Finding{{
		Reason: reasons.PodStuckTerminating, Severity: detection.Warning,
		Since: requested,
		Summary: "Pod has been terminating for " +
			format.Duration(ctx.Now.Sub(requested)),
		Evidence: finalizerEvidence(e),
	}}
}

// deletionTimes returns when the pod's deletion was requested and when it
// was due to be over. The API server sets deletionTimestamp to the request
// plus the grace period, so a pod is only stuck once that deadline has
// passed by the threshold. A pod without the attributes (seen before they
// existed) counts from the moment kwatch saw it deleting.
func deletionTimes(e inventory.Entity) (requested, deadline time.Time) {
	deadline = timestamp(e, kube.AttrDeletionTime)
	if deadline.IsZero() {
		seen := valueSince(e, kube.AttrDeleting)
		return seen, seen
	}
	grace, _ := number(e, kube.AttrTerminationGrace)
	return deadline.Add(-time.Duration(grace) * time.Second), deadline
}

func (d Pod) pending(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	status, reason, since := condition(e, "PodScheduled")
	if status == "False" && reason == reasons.SchedulingGated {
		gated := d.thresholds.Pending * gatedPendingFactor
		if !sustained(ctx, "pod-gated", since, gated) {
			return nil
		}
		return []detection.Finding{{
			Reason: reasons.SchedulingGated, Severity: detection.Warning,
			Since: since,
			Summary: "Pod is held by scheduling gates that were never " +
				"removed",
		}}
	}
	if status == "False" {
		// While a pool boots, capacity for the pod is on its way.
		wait := d.thresholds.Pending + bootGraceFor(ctx, e) +
			scaleUpGrace(ctx, e)
		if !sustained(ctx, "pod-unschedulable", since, wait) {
			return nil
		}
		return []detection.Finding{{
			Reason: reasons.Unschedulable, Severity: detection.Warning,
			Since: since,
			Summary: "Pod cannot be scheduled (" + reason + ") for " +
				format.Duration(ctx.Now.Sub(since)),
			Evidence: unschedulableEvidence(ctx, e),
			Place: oversizedPlace(ctx, e.ID,
				conditionMessage(e, "PodScheduled")),
		}}
	}
	if status == "" {
		return d.unscheduled(ctx, e)
	}
	return d.notStarted(ctx, e)
}

// notStarted reports a pod scheduled long ago that has not started.
func (d Pod) notStarted(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	// Scheduled but not started: container-level findings explain image
	// and configuration incidents, so only a long wait is reported here.
	started := timestamp(e, kube.AttrStartTime)
	if started.IsZero() {
		// No start time yet: count from when the phase was first seen.
		started = valueSince(e, kube.AttrPhase)
	}
	// A pod cannot have waited before it existed.
	if created := timestamp(e, kube.AttrCreated); started.Before(created) {
		started = created
	}
	// A running init container is the pod doing its first job (a
	// migration, a download): InitWait judges how long that may take.
	if initRunning(ctx, e.ID) {
		return nil
	}
	wait := time.Duration(float64(d.thresholds.Pending)*
		startedPendingFactor) + bootGraceFor(ctx, e)
	if !sustained(ctx, "pod-pending", started, wait) {
		return nil
	}
	finding := detection.Finding{
		Reason: reasons.PodPending, Severity: detection.Warning,
		Since:   started,
		Summary: "Pod has been Pending since it was scheduled",
	}
	if pullingImage(ctx, e) {
		finding.Reason = reasons.ImagePullSlow
		finding.Summary = "Pod is still pulling its image"
	}
	return []detection.Finding{finding}
}

// unscheduled reports a pending pod without any scheduling condition: no
// scheduler has looked at it, which is how a stopped scheduler shows, or
// it chose a node and has not placed the pod there.
func (d Pod) unscheduled(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	created := timestamp(e, kube.AttrCreated)
	wait := d.thresholds.Pending + bootGraceFor(ctx, e)
	if created.IsZero() ||
		!sustained(ctx, "pod-unscheduled", created, wait) {
		return nil
	}
	return []detection.Finding{{
		Reason: reasons.PodPending, Severity: detection.Warning,
		Since: created,
		Summary: unscheduledSummary(ctx, e) +
			format.Duration(ctx.Now.Sub(created)),
	}}
}

// notReady reports a running pod that stays unready. A pod that has not
// been ready since its containers started gets the startup budget its own
// probes declare; one that served and then lost readiness gets only the
// NotReady threshold.
func (d Pod) notReady(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if flag(e, kube.AttrReady) || unreadyOnlyByFinished(ctx, e) {
		return nil
	}
	since := timestamp(e, kube.AttrReadySince)
	threshold := d.thresholds.NotReady
	if budget := startupBudget(ctx, e.ID); budget > threshold &&
		!servedSinceStart(e) {
		threshold = budget
	}
	threshold += replacementGraceFor(ctx, e)
	if !sustained(ctx, "pod-not-ready", since, threshold) {
		return nil
	}
	s := detection.Finding{
		Reason: reasons.ContainersNotReady, Severity: detection.Warning,
		Since: since, Summary: notReadySummary(ctx.Now, since),
	}
	// A start inside what the workload's pods usually need is the
	// usual start, a slow one that the digest can carry.
	readyJudgement(ctx, e, since).apply(&s)
	withReadinessGates(&s, e)
	return []detection.Finding{s}
}

// servedSinceStart reports a pod that was ready after its containers
// started: its Ready condition turned false after the start, which a
// pod still starting up (false since before the start) never did.
func servedSinceStart(e inventory.Entity) bool {
	started := timestamp(e, kube.AttrContainersStarted)
	since := timestamp(e, kube.AttrReadySince)
	return !started.IsZero() && since.After(started)
}

func startupBudget(
	ctx detection.Context, pod inventory.EntityID,
) time.Duration {
	var longest time.Duration
	for _, id := range ctx.Model.Related(
		pod, inventory.PartOf, inventory.Incoming,
	) {
		attr, ok := ctx.Model.Attribute(id, kube.AttrProbeBudget)
		if !ok {
			continue
		}
		if seconds, ok := attr.Value.AsNumber(); ok {
			if budget := time.Duration(seconds) * time.Second; budget > longest {
				longest = budget
			}
		}
	}
	return min(longest, maxStartupBudget)
}

func conditionMessage(e inventory.Entity, conditionType string) string {
	return text(e, kube.ConditionKey(conditionType)+
		kube.AttrConditionMessage)
}

// nodeShutdownReason is the status reason of a pod the kubelet refused
// or ended because its node is shutting down.
const nodeShutdownReason = "NodeShutdown"

// disrupted reports a pod Kubernetes is terminating on purpose: the
// DisruptionTarget condition marks preemption, API eviction, taint
// manager deletion, pod GC, graceful node shutdown and scale-down, and
// the NodeShutdown status reason marks a pod of a node that is going
// away. Such a pod ends Failed without having failed.
func disrupted(e inventory.Entity) bool {
	status, _, _ := condition(e, "DisruptionTarget")
	return status == "True" || text(e, kube.AttrReason) == nodeShutdownReason
}

// nodePressureEviction reports the kubelet evicting a pod for node
// pressure (status reason Evicted; a graceful node shutdown uses reason
// Terminated instead). It is a real symptom of the node's condition, so
// it stays visible and is attributed to the node.
func nodePressureEviction(e inventory.Entity) bool {
	_, reason, _ := condition(e, "DisruptionTarget")
	return reason == "TerminationByKubelet"
}

// unschedulableEvidence is the scheduler's message plus, when it names
// a CPU or memory shortage, the numbers behind it.
func unschedulableEvidence(
	ctx detection.Context, e inventory.Entity,
) []detection.Evidence {
	message := conditionMessage(e, "PodScheduled")
	out := []detection.Evidence{{Label: "scheduler", Value: message}}
	out = append(out, capacityEvidence(ctx, e.ID, message)...)
	return append(out, fitEvidence(ctx, e)...)
}

// notReadySummary says how long a pod has not been ready. Without a
// known start it says only that it is not ready: a duration from the
// zero time would read as centuries.
func notReadySummary(now, since time.Time) string {
	if since.IsZero() {
		return "Pod is not ready"
	}
	return "Pod has not been ready for " + format.Duration(now.Sub(since))
}
