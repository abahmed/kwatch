package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// An edited ClusterRole is a suspect only for the accounts it is bound
// to: an operator that updates its own role at the same time is not why
// another account was refused.
func TestEditedRoleNeedsABindingToTheRefusedAccount(t *testing.T) {
	for _, tc := range []struct {
		name, holder string
		blamed       bool
	}{
		{"bound to the account", "shop/api", true},
		{"bound to another account", "lab/operator", false},
		{"bound to nobody kwatch knows", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			role := inventory.CoreID(kube.KindClusterRole, "", "operator")
			f.add(role)
			f.change(role, 1, "rules")
			if tc.holder != "" {
				binding := inventory.CoreID(
					kube.KindClusterRoleBinding, "", "operator")
				f.observe(binding, map[string]inventory.Value{
					kube.AttrRBACRole: inventory.Text(
						"ClusterRole/operator"),
					kube.AttrRBACAccounts: inventory.Text(tc.holder)})
			}
			pods := f.workload("shop", "api", 2)
			runAs(f, "api", pods...)
			for _, pod := range pods {
				f.fail(containerOf(pod), "CrashLoop", failingH, 2,
					quotedForbidden("api"))
			}
			if got := blames(f.explain(), role); got != tc.blamed {
				t.Fatalf("role blamed = %v, want %v", got, tc.blamed)
			}
		})
	}
}
