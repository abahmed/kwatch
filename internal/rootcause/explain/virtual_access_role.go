package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// roleOfOthers reports a Role or ClusterRole that some binding gives to
// other accounts and none gives to accounts: editing it cannot be why
// they were refused. It says no whenever kwatch may have missed the
// binding that ties the two: the bindings are not watched, no binding
// names the role, or one that changed names no known subject.
func (v *view) roleOfOthers(
	role inventory.EntityID, accounts []inventory.EntityID,
) bool {
	if role.Kind != kube.KindRole && role.Kind != kube.KindClusterRole ||
		len(accounts) == 0 || !v.bindingsVisible() {
		return false
	}
	bound := false
	for _, binding := range v.bindingsKnown() {
		if held, known := v.bindingRole(binding); known && held != role {
			continue
		}
		if !v.bindsOtherAccounts(binding, accounts) {
			return false
		}
		bound = true
	}
	return bound
}

// bindingsKnown are the bindings that exist and the ones changed or
// deleted in the window.
func (v *view) bindingsKnown() []inventory.EntityID {
	var out []inventory.EntityID
	for _, kind := range []inventory.Kind{
		kube.KindClusterRoleBinding, kube.KindRoleBinding} {
		out = append(out, v.s.Model.Entities(kind)...)
	}
	for _, id := range v.changedRBAC() {
		if (id.Kind == kube.KindRoleBinding ||
			id.Kind == kube.KindClusterRoleBinding) &&
			!slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// bindingRole is the role a binding refers to, read from the binding or
// from what its deletion handed over.
func (v *view) bindingRole(
	binding inventory.EntityID,
) (inventory.EntityID, bool) {
	text := ""
	if e, ok := v.s.Model.Entity(binding); ok {
		text = attrText(e, kube.AttrRBACRole)
	} else if gone, ok := v.s.Model.(goneAttributes); ok {
		if value, ok := gone.GoneAttribute(
			binding, kube.AttrRBACRole); ok {
			text = value.AsText()
		}
	}
	return roleRefID(binding, text)
}
