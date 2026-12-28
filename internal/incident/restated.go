package incident

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
)

// restatedOnce is restated as it was decided when the reason was first
// remembered: what clears later (a condition the repeat confirmed) must
// not turn the repeat into news, nor an improvement into an update.
func restatedOnce(p *Incident, reason string) bool {
	if again, ok := p.rootReasons[reason]; ok {
		return again
	}
	return restated(p, reason)
}

// restated reports a reason that only repeats, at a later stage, what
// p already says. A workload whose Service has no endpoints is not
// serving, and people were told so; learning that its pods run but never
// become ready adds a stage to that story, not a new problem.
//
// "Never became healthy" and "missed its deadline" are news only while
// nothing else says what fails.
func restated(p *Incident, reason string) bool {
	if strings.HasPrefix(reason, reasons.UnusualEventPrefix) {
		return eventRestated(p, reason)
	}
	if reason == reasons.CustomResourceFailure {
		// A Rollout whose pods crash turns Degraded minutes later: its
		// conditions say so, and people were told of the pods.
		return containerFails(p)
	}
	if waitingReasons[reason] {
		return failureTold(p, reason)
	}
	if stuckReasons[reason] {
		return causeTold(p) || failureTold(p, reason)
	}
	if again, ok := laterRestated(p, reason); ok {
		return again
	}
	if reason == reasons.ReleaseRegression {
		return p.PreviousServes || containerFails(p)
	}
	if reason != reasons.WorkloadNeverReady {
		return false
	}
	if neverHealthy(p) {
		return failureTold(p, reason)
	}
	for key, s := range p.Members {
		if !s.Advisory && notReadyTold[key.Reason] {
			return true
		}
	}
	return false
}

// laterRestated decides for the reasons that count a CronJob's runs or
// a claim's wait; ok is false for any other reason.
func laterRestated(p *Incident, reason string) (again, ok bool) {
	switch reason {
	case reasons.PersistentVolumeClaim:
		// People were told that the volume cannot be made; that the
		// claim still waits for it minutes later is the same story.
		return hasReason(p, reasons.ProvisioningFailed), true
	case reasons.CronJobRepeatedFailure:
		// People were told that the last run failed and why; that the
		// next runs fail too is the same story. A higher tier still
		// counts on its own.
		_, told := p.rootReasons[reasons.CronJobLastRunFailed]
		return told || hasReason(p, reasons.CronJobLastRunFailed), true
	case reasons.CronJobNoRecentSuccess:
		// Runs that fail for a reason people were told do not succeed.
		return failureTold(p, reason), true
	}
	return false, false
}

// waitingReasons only say that a pod has waited for some minutes. They
// name no fault: what keeps the pod waiting has a finding of its own.
var waitingReasons = map[string]bool{
	reasons.ContainersNotReady: true,
	reasons.PodPending:         true,
}

// failureTold reports a failing member, other than those of reason, that
// says what is wrong with the pods: that they are still not ready, or
// their rollout not done, minutes later is then no news.
func failureTold(p *Incident, reason string) bool {
	for key, s := range p.Members {
		if !s.Advisory && !s.Symptom && key.Reason != reason &&
			!waitingReasons[key.Reason] && !stuckReasons[key.Reason] &&
			!strings.HasPrefix(key.Reason, reasons.UnusualEventPrefix) {
			return true
		}
	}
	return false
}

// neverHealthy reports a workload whose first rollout never became
// healthy: that it never worked since it was created is news of its own
// (compose/first_rollout.go), unlike a workload that stopped being ready.
func neverHealthy(p *Incident) bool {
	for key, s := range p.Members {
		if key.Reason != reasons.WorkloadNeverReady {
			continue
		}
		for _, e := range s.Evidence {
			if e.Label == detection.EvidenceNeverHealthy {
				return true
			}
		}
	}
	return false
}

// notReadyTold are findings that already say the workload's pods are not
// ready: learning later that they run but never got ready says nothing
// new (WorkloadNeverReady).
var notReadyTold = map[string]bool{
	reasons.ServiceNoEndpoints:   true,
	reasons.ReadinessProbeFailed: true,
	reasons.ContainersNotReady:   true,
}

// eventRestated reports a repeated Warning event on the root
// (UnusualEvent.*) while the root has a failing finding of its own, such
// as a condition that is not ready: the repeat only confirms what the
// incident already says. It never counts by itself, so the event's
// window opening or closing sends nothing either.
func eventRestated(p *Incident, reason string) bool {
	for key, s := range p.Members {
		if key.Entity == p.Root && key.Reason != reason && !s.Advisory &&
			!s.Symptom &&
			!strings.HasPrefix(key.Reason, reasons.UnusualEventPrefix) {
			return true
		}
	}
	return false
}

// hasReason reports a member with the reason.
func hasReason(p *Incident, reason string) bool {
	for key := range p.Members {
		if key.Reason == reason {
			return true
		}
	}
	return false
}
