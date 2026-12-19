package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A change kwatch did not see: the policy that stops a call exists, but
// no change of it is recorded, because it was made while kwatch was not
// watching (before it started, or inside a gap a relist closed) or the
// record expired. A policy that has always been there is not what broke
// a call, so the policy row stays quiet; but a verdict that blames the
// caller or the called workload would be stated on evidence that cannot
// see this policy either, so it is held like one over an unreadable
// kind.

// policyDoubt says in plain words why a call failure of effect may be a
// network policy: the kind is unreadable, or a policy that stops the
// call has no recorded change. Nil when the policies explain nothing
// that is missing.
func (v *view) policyDoubt(effect inventory.EntityID) []string {
	if !v.s.verifiable(kube.KindNetworkPolicy) {
		return []string{rootcause.UnverifiedScope(
			inventory.EntityID{Kind: kube.KindNetworkPolicy})}
	}
	if v.policyChangeMissed(effect) {
		return []string{rootcause.UnverifiedScope(inventory.EntityID{
			Kind: kube.KindNetworkPolicy, Namespace: effect.Namespace})}
	}
	return nil
}

// policyChangeMissed reports a policy that stops a call the effect's
// pod makes while no change of it is recorded.
func (v *view) policyChangeMissed(effect inventory.EntityID) bool {
	pod, ok := v.callerPod(effect)
	if !ok {
		return false
	}
	for _, edge := range v.callEdges(pod) {
		block, blocked := kube.CallBlocked(v.s.Model, pod,
			edge.service, edge.port)
		if !blocked {
			continue
		}
		for _, policy := range block.Policies {
			if len(v.changesOf(policy)) == 0 {
				return true
			}
		}
	}
	return false
}

// callerPod is the pod behind a failure that is a call: the pod itself,
// the container of a pod, or a workload whose log names the call.
func (v *view) callerPod(
	effect inventory.EntityID,
) (inventory.EntityID, bool) {
	if pod, ok := v.unitOf(effect); ok {
		return pod, true
	}
	if pod, ok := v.loggedCaller(effect); ok {
		return pod, true
	}
	pods := v.ownedPods(effect)
	if len(pods) == 0 {
		return inventory.EntityID{}, false
	}
	sortIDs(pods)
	return pods[0], true
}
