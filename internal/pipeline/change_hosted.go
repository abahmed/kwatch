package pipeline

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// goneOf is what a deletion at at hands over for the store: the
// attributes the model holds on the tombstone and, for a node, the
// owners of the pods that ran on it (hostedOwners). The pods themselves
// are not persisted, so without this a restart forgets which workloads a
// removed node served.
func (w *historyWriter) goneOf(
	id inventory.EntityID, at time.Time,
) map[string]inventory.Value {
	gone := w.model.GoneAttributes(id)
	if id.Kind != kube.KindNode {
		return gone
	}
	owners := hostedOwners(w.model, id, at)
	if len(owners) == 0 {
		return gone
	}
	if gone == nil {
		gone = map[string]inventory.Value{}
	}
	gone[kube.AttrNodeHosted] = inventory.Text(strings.Join(owners, " "))
	return gone
}

// hostedOwners are the owners, as entity keys in order, of the pods that
// run on node, or ran on it when they were deleted within
// explain.DefaultWindow before at, when node was removed: the window in
// which the engine ties a pod's deletion to a node. A pod that left
// longer before, and may run elsewhere since, was no workload the node
// served when it went.
func hostedOwners(
	model *inventory.Model, node inventory.EntityID, at time.Time,
) []string {
	pods := model.Related(node, inventory.RunsOn, inventory.Incoming)
	since := at.Add(-explain.DefaultWindow)
	for _, pod := range model.FormerSources(node, inventory.RunsOn) {
		if deletedSince(model, pod, since) {
			pods = append(pods, pod)
		}
	}
	var out []string
	for _, pod := range pods {
		owners := slices.Concat(
			model.Related(pod, inventory.OwnedBy, inventory.Outgoing),
			model.FormerRelated(pod, inventory.OwnedBy))
		for _, owner := range owners {
			out = append(out, owner.String())
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// deletedSince reports a deletion of id at since or later.
func deletedSince(
	model *inventory.Model, id inventory.EntityID, since time.Time,
) bool {
	for _, change := range model.Changes(id, since) {
		if change.Deleted {
			return true
		}
	}
	return false
}
