package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// addedAfterIsolation reports a NetworkPolicy alternative created after
// the chosen NetworkPolicy, restricting no direction the chosen one did
// not already restrict. Policies only add allowed traffic to the pods
// they both select, so the later one cannot have cut off what the
// earlier one already isolated: the first policy is the cause, the
// second no rival. The order is the one the creations recorded.
func addedAfterIsolation(
	model inventory.Reader, alt, chosen explain.Cause,
) bool {
	if model == nil || alt.Root.Kind != kube.KindNetworkPolicy ||
		chosen.Root.Kind != kube.KindNetworkPolicy {
		return false
	}
	first, ok := createdAt(chosen)
	if !ok {
		return false
	}
	second, ok := createdAt(alt)
	if !ok || !second.After(first) {
		return false
	}
	early, ok := policyRules(model, chosen.Root)
	if !ok {
		return false
	}
	late, ok := policyRules(model, alt.Root)
	return ok && (!late.Egress || early.Egress) &&
		(!late.Ingress || early.Ingress)
}

// createdAt is when the cause's root was created, as its changes
// recorded it.
func createdAt(c explain.Cause) (time.Time, bool) {
	for _, change := range c.Changes {
		if change.Created && !change.At.IsZero() {
			return change.At, true
		}
	}
	return time.Time{}, false
}

// policyRules are the stored rules of a NetworkPolicy.
func policyRules(
	model inventory.Reader, id inventory.EntityID,
) (kube.PolicyRules, bool) {
	attr, ok := model.Attribute(id, kube.AttrPolicyRules)
	if !ok {
		return kube.PolicyRules{}, false
	}
	return kube.ParsePolicyRules(attr.Value.AsText())
}
