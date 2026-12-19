package pipeline

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// goneOf is what a deletion hands over for the store: the attributes the
// model holds on the tombstone and, for a node, the owners of the pods
// that ran on it (hostedOwners). The pods themselves are not persisted,
// so without this a restart forgets which workloads a removed node
// served.
func (w *historyWriter) goneOf(
	id inventory.EntityID,
) map[string]inventory.Value {
	gone := w.model.GoneAttributes(id)
	if id.Kind != kube.KindNode {
		return gone
	}
	owners := hostedOwners(w.model, id)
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
// run on node or ran on it when they were deleted.
func hostedOwners(
	model *inventory.Model, node inventory.EntityID,
) []string {
	pods := slices.Concat(
		model.Related(node, inventory.RunsOn, inventory.Incoming),
		model.FormerSources(node, inventory.RunsOn))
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
