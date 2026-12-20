package explain

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// admissionCheck is one kind of object that can refuse the creates of a
// controller: a webhook, a quota, a LimitRange, a namespace's Pod
// Security label, a validating policy. Every "creation rejected by X"
// question goes through this table: which objects may be rejecting (hops),
// what state the effect's own error text shows for one (modes), and
// whether that text rules it out (ruledOut).
type admissionCheck struct {
	// hops lead from a controller that cannot create objects to the
	// objects of this kind that may be rejecting the creates.
	hops func(v *view, controller inventory.EntityID) []hop
	// modes are the pseudo modes of an object of this kind, read from
	// the effect's error. Nil when the kind has none.
	modes func(
		v *view, id, effect inventory.EntityID, link LinkType,
	) []modeHealth
	// exclusive makes modes the only source of the kind's pseudo
	// modes, even when it finds none.
	exclusive bool
	// ruledOut reports that the lower-cased error names something else
	// as the refuser. Nil when the text never rules the kind out.
	ruledOut func(v *view, id inventory.EntityID, text string) bool
}

// admissionChecks lists the checks in the order their hops are tried.
// Each kind that can refuse a create is listed under its entity kind.
var admissionChecks = []struct {
	kinds []inventory.Kind
	// groups are API groups whose objects of every kind have the
	// check: a tool that makes a kind per policy.
	groups []string
	check  admissionCheck
}{
	{kinds: admitKinds, check: admissionCheck{
		hops:      (*view).webhookAdmitHops,
		modes:     (*view).admissionModes,
		exclusive: true,
		ruledOut:  (*view).otherWebhook,
	}},
	{kinds: []inventory.Kind{kube.KindQuota}, check: admissionCheck{
		hops:     (*view).quotaAdmitHops,
		ruledOut: (*view).otherQuota,
	}},
	{kinds: []inventory.Kind{kube.KindNamespace}, check: admissionCheck{
		modes: (*view).podSecurityModes,
	}},
	{kinds: []inventory.Kind{kube.KindLimitRange}, check: admissionCheck{
		modes: (*view).limitRangeModes,
	}},
	{kinds: []inventory.Kind{kindAdmissionPolicy}, check: admissionCheck{
		hops:  (*view).policyAdmitHops,
		modes: (*view).policyModes,
	}},
	{groups: kube.RefusalGroups(), check: toolPolicyCheck},
	{kinds: []inventory.Kind{kube.KindRole}, check: admissionCheck{
		modes: (*view).roleShortModes,
	}},
	{kinds: []inventory.Kind{kube.KindAccount}, check: admissionCheck{
		hops: (*view).accountAdmitHops,
	}},
}

// admissionCheckFor is the check of an entity, if it can refuse
// creates: by its kind, or by its API group.
func admissionCheckFor(id inventory.EntityID) (admissionCheck, bool) {
	for _, entry := range admissionChecks {
		if slices.Contains(entry.kinds, id.Kind) ||
			id.Group != "" && slices.Contains(entry.groups, id.Group) {
			return entry.check, true
		}
	}
	return admissionCheck{}, false
}

// allAdmitHops lead from a controller that cannot create objects to
// everything that may be rejecting the creates.
func (v *view) allAdmitHops(controller inventory.EntityID) []hop {
	var out []hop
	for _, entry := range admissionChecks {
		if entry.check.hops != nil {
			out = append(out, entry.check.hops(v, controller)...)
		}
	}
	return out
}

// refusalModes are the pseudo modes of an object that may have refused
// the effect's creates; ok is false for kinds that never do.
func (v *view) refusalModes(
	id, effect inventory.EntityID, link LinkType,
) (modes []modeHealth, ok bool) {
	check, found := admissionCheckFor(id)
	if !found || check.modes == nil {
		return nil, false
	}
	modes = check.modes(v, id, effect, link)
	return modes, len(modes) > 0 || check.exclusive
}

// admitsElsewhere reports whether an admission candidate is ruled out
// by the effect's own words: the error names another webhook or quota,
// or the webhook fails open, so its failed call rejected nothing. A
// webhook that added what Pod Security refused is never ruled out: it
// mutated the pod whatever its failure policy.
func (v *view) admitsElsewhere(id, effect inventory.EntityID) bool {
	check, ok := admissionCheckFor(id)
	if !ok || check.ruledOut == nil || v.injectedInto(id, effect) {
		return false
	}
	return check.ruledOut(v, id, strings.ToLower(v.text(effect)))
}
