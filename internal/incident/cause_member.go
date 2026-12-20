package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// isMemberOf reports an entity that belongs to a group cause: a pod a
// workload owns, a pod a Service selects, a node of a zone or a pool.
// Blaming the group and blaming one of its members is one story told at
// two depths, so a member is never the rival of its own group.
func isMemberOf(
	model inventory.Reader, member, group inventory.EntityID,
) bool {
	if model == nil || member == group {
		return false
	}
	if slices.Contains(kube.OwnedPods(model, group), member) {
		return true
	}
	return slices.Contains(kube.SelectedPodsOf(model, group), member) ||
		slices.Contains(model.Related(
			group, inventory.PartOf, inventory.Incoming), member)
}

// isServedBy reports a front object whose Service is backed by the
// pods of backend: an APIService or webhook and the workload behind it.
// Blaming the front and blaming its failing backend is one story told
// at two depths, the backend being the deeper cause, so the front is
// never the rival of its own backend.
func isServedBy(
	model inventory.Reader, front, backend inventory.EntityID,
) bool {
	if model == nil || front == backend {
		return false
	}
	pods := kube.OwnedPods(model, backend)
	for _, svc := range model.Related(
		front, inventory.Serves, inventory.Outgoing) {
		for _, link := range kube.Links(model, svc) {
			if link.Type == inventory.Selects &&
				slices.Contains(pods, link.To) {
				return true
			}
		}
	}
	return false
}

// explainsOwnPods reports an alternative that explains a failure of a
// pod the cause owns and does not explain itself: a scheduler without
// room for the cause's own pod is why the cause fails, one step
// upstream of it. It is the cause's cause, told as a step of the chain,
// never as a second explanation. A pod the cause explains too, as a
// rollout explains its own pods, is a failure both claim.
func explainsOwnPods(
	model inventory.Reader, alt, cause explain.Cause,
) bool {
	if model == nil {
		return false
	}
	pods := kube.OwnedPods(model, cause.Root)
	for _, id := range alt.Covers {
		if slices.Contains(pods, id) && !slices.Contains(cause.Covers, id) {
			return true
		}
	}
	return false
}
