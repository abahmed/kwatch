package pipeline

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// podWorkloads are, for a pod that joined or left a ReplicaSet, the
// workloads that own that ReplicaSet, when the pod is the first of them
// to run or the last to go. A workload is judged by its running pods
// too (the risk detector reads their containers), yet the model only
// touches the ReplicaSet the pod names. Without this a Deployment seen
// before its pods is judged without them until its own object changes,
// while a restart's list judges it with them at once. Pods of one
// template read the same, so the other joins and leaves change nothing
// and are not judged again: a new template changes the workload itself.
func (e *Engine) podWorkloads(
	o inventory.Observation, update inventory.Update,
) []inventory.EntityID {
	owned := o.Kind == inventory.Related && o.Relation == inventory.OwnedBy
	if o.Entity.Kind != kube.KindPod || !owned && o.Kind != inventory.Gone {
		return nil
	}
	// The pod that joined is running; the one that left is gone.
	most := 1
	if o.Kind == inventory.Gone {
		most = 0
	}
	var out []inventory.EntityID
	for _, id := range update.Touched {
		if id.Kind != kube.KindReplicaSet {
			continue
		}
		owner, ok := inventory.Owner(e.deps.Model, id)
		if ok && owner != id && !runsMoreThan(e.deps.Model, owner, most) {
			out = append(out, owner)
		}
	}
	return out
}

// runsMoreThan reports whether more than most pods of workload, owned
// directly or through its ReplicaSets, have not finished.
func runsMoreThan(
	model inventory.Reader, workload inventory.EntityID, most int,
) bool {
	running := 0
	for _, child := range model.Related(workload, inventory.OwnedBy,
		inventory.Incoming) {
		pods := []inventory.EntityID{child}
		if child.Kind == kube.KindReplicaSet {
			pods = model.Related(child, inventory.OwnedBy,
				inventory.Incoming)
		}
		for _, pod := range pods {
			if pod.Kind == kube.KindPod && !podFinished(model, pod) {
				running++
			}
		}
		if running > most {
			return true
		}
	}
	return false
}

// podFinished reports a pod in a finished phase, read without copying
// it.
func podFinished(model inventory.Reader, pod inventory.EntityID) bool {
	phase, ok := model.Attribute(pod, kube.AttrPhase)
	return ok && kube.FinishedPhase(phase.Value.AsText())
}
