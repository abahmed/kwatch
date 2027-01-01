package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A node's network and storage agents are not ready for the first
// minutes of the node, and again for a moment each time one of their
// pods starts: the kubelet cannot set up the sandboxes of the pods
// placed there until they are. That is warm-up, and it ends by itself.
// The pods the kubelet then starts were set up: their earlier sandbox
// errors are over, whatever they fail of now (setupOver). A node is
// blamed only for pods it still has not set up once its warm-up is over
// (setupStuck).

// setupWarmUp is how long after a node joined, or after a pod of an
// agent that serves it started, its agents may still be starting. It is
// the time the event detector holds the same errors back on a young
// node (kube.BootWindow).
const setupWarmUp = kube.BootWindow

// setupStuck is setupFails for a pod whose node is past its warm-up:
// the pod was still not set up when the warm-up ended. Before that the
// pod asks to be solved again when it ends.
func (v *view) setupStuck(pod inventory.EntityID) bool {
	if !v.setupFails(pod) {
		return false
	}
	if end := v.warmUpEnd(pod); v.s.Now.Before(end) {
		v.decidesAt(end)
		return false
	}
	return true
}

// setupOver reports a pod whose containers started at or after the last
// note naming what a node agent does for it: the kubelet starts
// containers only once the pod's network and volumes are set up.
func (v *view) setupOver(pod inventory.EntityID) bool {
	if pod.Kind != kube.KindPod {
		return false
	}
	e, ok := v.s.Model.Entity(pod)
	if !ok {
		return false
	}
	started, ok := attrTime(e, kube.AttrContainersStarted)
	if !ok {
		return false
	}
	last, ok := v.lastSetupNote(pod)
	return ok && !started.Before(last)
}

// agentErrorText is the error text a row that asks for SignalNodeAgent
// reads: errorText, or nothing once the pod has started since its last
// such error (setupOver).
func (v *view) agentErrorText(id inventory.EntityID) string {
	if v.setupOver(id) {
		return ""
	}
	return v.errorText(id)
}

// lastSetupNote is when the pod last reported an error naming what a
// node agent does for it.
func (v *view) lastSetupNote(pod inventory.EntityID) (time.Time, bool) {
	var last time.Time
	for _, note := range v.s.Model.Notes(pod, v.since) {
		if note.At.After(last) && hasSignal(SignalNodeAgent, note.Message) {
			last = note.At
		}
	}
	return last, !last.IsZero()
}

// warmUpEnd is when the warm-up of the pod's node ends: setupWarmUp
// after the node was created or after the newest start of a pod of an
// agent serving it, whichever is later. Zero when neither is known.
func (v *view) warmUpEnd(pod inventory.EntityID) time.Time {
	node, ok := v.nodeOf(pod)
	if !ok {
		return time.Time{}
	}
	var began time.Time
	if e, ok := v.s.Model.Entity(node); ok {
		began = attributeTime(e, kube.AttrCreated)
	}
	for _, agent := range v.servingAgents(node) {
		if e, ok := v.s.Model.Entity(agent.pod); ok {
			began = maxTime(began,
				attributeTime(e, kube.AttrContainersStarted))
		}
	}
	if began.IsZero() {
		return time.Time{}
	}
	return began.Add(setupWarmUp)
}
