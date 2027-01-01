package detectors

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// recoveredBefore reports whether note is history: the object it is
// about is fully ready now, and it was already ready when the note was
// written or when kwatch first saw it that way. A restarting kwatch
// replays the events of the last minutes; one about a failure the
// object has since recovered from must not open an incident.
// An event that arrives after the object was seen ready still counts,
// unless its reason is one a ready object gets without any effect
// (steadyReasons) and it is not a volume that keeps failing to refresh
// (staleVolume).
func recoveredBefore(e inventory.Entity, note inventory.Note) bool {
	since, ok := readySince(e)
	return ok && (since.After(note.At) ||
		steadyReasons[note.Reason] && !staleVolume(note))
}

// steadyReasons are Warning events that a pod or workload gets while it
// stays fully ready, and that never change that: a volume refresh that
// timed out (the kubelet retries it), a probe that passed with a warning,
// a controller that met a transient quota or admission refusal and then
// created every pod. They matter only while the object is not ready (a pod
// stuck in ContainerCreating, a controller still short of pods), so a
// ready object keeps them as evidence and opens no incident. A volume
// event that keeps repeating is the exception (staleVolume).
var steadyReasons = map[string]bool{
	"FailedMount":        true,
	"FailedAttachVolume": true,
	"FailedCreate":       true,
	"ProbeWarning":       true,
}

// readySince says whether e is fully ready, and since when: for a
// workload, since its ready count took the value it has; for a pod,
// since it became ready; for a container, since kwatch saw it ready (its
// status has no transition time: a kill-time event such as a failed
// preStop hook, written before the restarted container turned ready, is
// history once it is); for a claim, since it bound; for a custom
// resource, since its Ready condition turned True, provided no other
// condition reports a failure.
func readySince(e inventory.Entity) (time.Time, bool) {
	switch e.ID.Kind {
	case kube.KindDaemonSet:
		desired, ok := number(e, kube.AttrDesiredReplicas)
		ready, _ := number(e, kube.AttrReadyReplicas)
		unavailable, _ := number(e, kube.AttrUnavailable)
		return valueSince(e, kube.AttrReadyReplicas),
			ok && desired > 0 && ready >= desired && unavailable == 0
	case kube.KindDeployment, kube.KindStatefulSet, kube.KindReplicaSet:
		want, ok := number(e, kube.AttrReplicas)
		ready, _ := number(e, kube.AttrReadyReplicas)
		return valueSince(e, kube.AttrReadyReplicas),
			ok && want > 0 && ready >= want
	case kube.KindPod:
		if !flag(e, kube.AttrReady) {
			return time.Time{}, false
		}
		if at := timestamp(e, kube.AttrReadySince); !at.IsZero() {
			return at, true
		}
		return valueSince(e, kube.AttrReady), true
	case kube.KindContainer:
		if !flag(e, kube.AttrReady) {
			return time.Time{}, false
		}
		return valueSince(e, kube.AttrReady), true
	case kube.KindPVC:
		// A claim that bound has its volume: a failure to provision
		// it before that is history.
		return valueSince(e, kube.AttrPhase),
			text(e, kube.AttrPhase) == "Bound"
	}
	if flag(e, kube.AttrCustom) {
		return customReadySince(e)
	}
	return time.Time{}, false
}

func customReadySince(e inventory.Entity) (time.Time, bool) {
	status, _, since := condition(e, "Ready")
	if status != "True" || len(failingConditions(e)) > 0 {
		return time.Time{}, false
	}
	if since.IsZero() {
		since = valueSince(e, kube.ConditionKey("Ready"))
	}
	return since, true
}
