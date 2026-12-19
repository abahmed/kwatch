package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// NetworkPolicies are allow-lists that add up: once one policy selects
// a pod for a direction, the pod is isolated in that direction, and
// every further policy can only allow more. A policy created while
// another, with no change recorded since the history began, already
// selected the same pod for every direction it restricts cannot have
// cut off any of its calls. When both creations are recorded, both
// stay candidates and the incident orders them (addedAfterIsolation).

// withoutAddedPolicies drops from the policies selecting a pod those
// that only added allowed traffic to it (addsToStanding).
func (v *view) withoutAddedPolicies(
	selecting []inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, policy := range selecting {
		if !v.addsToStanding(policy, selecting) {
			out = append(out, policy)
		}
	}
	return out
}

// addsToStanding reports a policy whose only recorded change is its
// creation while another selecting policy, unchanged since before the
// history, restricts every direction it restricts.
func (v *view) addsToStanding(
	policy inventory.EntityID, selecting []inventory.EntityID,
) bool {
	late, read := v.policyRules(policy)
	if !v.onlyCreated(policy) || !read {
		return false
	}
	for _, other := range selecting {
		early, readEarly := v.policyRules(other)
		if other == policy || !readEarly || len(v.changesOf(other)) > 0 {
			continue
		}
		if (!late.Egress || early.Egress) &&
			(!late.Ingress || early.Ingress) {
			return true
		}
	}
	return false
}

// policyRules are the stored rules of a NetworkPolicy.
func (v *view) policyRules(id inventory.EntityID) (kube.PolicyRules, bool) {
	e, ok := v.s.Model.Entity(id)
	if !ok {
		return kube.PolicyRules{}, false
	}
	return kube.ParsePolicyRules(attrText(e, kube.AttrPolicyRules))
}
