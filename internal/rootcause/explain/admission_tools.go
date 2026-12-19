package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// toolPolicyCheck is the check of a policy object of a tool the cluster
// runs (Kyverno, Gatekeeper): it refused the creates of a controller
// when the error names it. Which tools, and how each names a policy, is
// data in the inventory (kube.Refusal); there is no code per tool. The
// refusal is the same pseudo mode as a ValidatingAdmissionPolicy's.
var toolPolicyCheck = admissionCheck{
	hops:  (*view).toolPolicyHops,
	modes: (*view).toolPolicyModes,
}

// deniedPolicies are the policy objects the error of effect's creates
// names.
func (v *view) deniedPolicies(effect inventory.EntityID) []inventory.EntityID {
	return kube.DeniedPolicies(v.s.Model, v.text(effect), effect.Namespace)
}

// toolPolicyHops lead from a controller that cannot create objects to
// the policy objects its error names: no other policy is a suspect.
func (v *view) toolPolicyHops(controller inventory.EntityID) []hop {
	return hopsTo(LinkAdmits, v.deniedPolicies(controller)...)
}

// toolPolicyModes: a policy object the effect's error names denied the
// creates.
func (v *view) toolPolicyModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link == LinkAdmits && slices.Contains(v.deniedPolicies(effect), id) {
		return pseudoFailing(ModePolicyDenied)
	}
	return nil
}
