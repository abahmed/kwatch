package explain

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func init() {
	scorers = append(scorers,
		scorer{"capacity-unseen", scoreCapacityUnseen})
}

// scoreCapacityUnseen vetoes the scheduler's capacity reason
// ("Insufficient cpu") for pods that were already waiting when kwatch
// began watching. The reason is true, but it says only that the nodes
// are full, not what filled them or took a node away: a node removed,
// drained or preempted for before the start leaves no trace in a first
// list, and the events that told of it may have expired. Such a wait is
// left without a cause rather than blamed on the shortage, or on the
// waiting pod for what it fails downstream (a Service without a ready
// backend), and the pods' own workload is not blamed for lack of a
// cause either (outcome.unseen). A pod that began to wait while kwatch
// watched is judged as usual, and so is a rollout's new pod: it asks
// for room its own new template sets, which nothing had to take away.
func scoreCapacityUnseen(v *view, c *candidate) outcome {
	switch {
	case c.id.Kind == KindScheduling && capacityReason(c.id.Name):
		if !v.effectsWaitedUnseen(c) {
			return outcome{}
		}
		return outcome{veto: "its pods were waiting before kwatch " +
			"began watching, so what took the room is not known",
			unseen: true}
	case c.id.Kind == kube.KindPod && !c.isSelf() &&
		v.capacityWaitUnseen(c.id):
		return outcome{veto: "it was waiting for a node before kwatch " +
			"began watching, so why no node has room is not known",
			unseen: true}
	}
	return outcome{}
}

// capacityReason reports a scheduler reason that says the nodes are
// full: "Insufficient cpu", "Insufficient memory".
func capacityReason(reason string) bool {
	return strings.HasPrefix(reason, "Insufficient")
}

// effectsWaitedUnseen reports a candidate whose pods all waited since
// before kwatch began watching, none of them a rollout's new pod.
func (v *view) effectsWaitedUnseen(c *candidate) bool {
	waited := false
	for _, effect := range c.others() {
		pod, ok := v.podOf(effect)
		if !ok {
			continue
		}
		if !v.waitedBeforeStart(pod) || v.rolloutPod(pod) {
			return false
		}
		waited = true
	}
	return waited
}

// capacityWaitUnseen reports a pod the scheduler finds no room for,
// waiting since before kwatch began watching, and not a rollout's new
// pod.
func (v *view) capacityWaitUnseen(pod inventory.EntityID) bool {
	reason, ok := v.schedulerVerdict(pod)
	return ok && capacityReason(reason) && v.waitedBeforeStart(pod) &&
		!v.rolloutPod(pod)
}

// rolloutPod reports a pod of the newest revision of a workload that
// has an earlier one: the new pod of a rollout.
func (v *view) rolloutPod(pod inventory.EntityID) bool {
	model := v.s.Model
	if deployment, ok := deploymentOf(model, pod); ok {
		newest, ok := v.s.newestReplicaSet(deployment)
		_, earlier := v.s.previousSet(deployment)
		return ok && earlier && directlyOwned(model, pod, newest)
	}
	workload, ok := revisionWorkloadOf(model, pod)
	if !ok {
		return false
	}
	newest, ok := controllerNewest(model, workload)
	_, earlier := controllerPrevious(model, workload)
	return ok && earlier != "" &&
		podOfRevision(model, pod, workload, newest)
}

// waitedBeforeStart reports a Pending pod created before kwatch began
// watching: it has waited since before the start, as a placed pod
// never goes back to Pending. Any time before the start counts, with
// no slack: what took the room went before the pod was made.
func (v *view) waitedBeforeStart(pod inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(pod)
	if !ok || v.s.Started.IsZero() {
		return false
	}
	created, ok := attrTime(e, kube.AttrCreated)
	return ok && created.Before(v.s.Started)
}

// removedAfterWait reports a node removal seen at or after kwatch began
// watching, for a pod that was already waiting then: the pod waited
// before the node went, so the removal is not why it waits. Its slack
// is none either, as a pod that waited at the start waited before any
// change seen live.
func (v *view) removedAfterWait(pod inventory.EntityID, at time.Time) bool {
	return v.waitedBeforeStart(pod) && !at.Before(v.s.Started)
}
