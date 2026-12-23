package explain

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// summaryOfApplied are the words of a Helm failure that only says what
// it installed did not come up.
var summaryOfApplied = []string{
	"timed out", "deadline exceeded", "not ready", "health check"}

// addAppliers lets a candidate that explains a workload also explain
// the failing GitOps object that applied it, when that object only
// reports the workload's poor health: one incident, at the workload's
// cause.
func (v *view) addAppliers(
	cs *candidateSet, failures []inventory.EntityID,
) {
	isFailure := map[inventory.EntityID]bool{}
	for _, f := range failures {
		isFailure[f] = true
	}
	for _, id := range sortedKeys(cs.byID) {
		c := cs.byID[id]
		for _, effect := range c.direct() {
			for _, app := range v.appliersOf(effect) {
				if app != c.id && app != effect && isFailure[app] &&
					v.followsApplied(app, effect) {
					cs.add(c.id, app, coverage{derived: true,
						match: rowMatch{row: summaryRow},
						chain: []inventory.EntityID{c.id, app}})
				}
			}
		}
	}
}

// withApplied adds to a focused solve the other side of an applied
// link: what a failing GitOps object applied that fails, and the
// failing object that applied a failure.
func (v *view) withApplied(
	all, every []inventory.EntityID,
) []inventory.EntityID {
	in := map[inventory.EntityID]bool{}
	for _, id := range all {
		in[id] = true
	}
	failing := map[inventory.EntityID]bool{}
	for _, id := range every {
		failing[id] = true
	}
	// Twice: a failed object brings its application, and that one
	// brings everything else it applied.
	for range 2 {
		for _, id := range every {
			for _, app := range v.appliersOf(id) {
				if failing[app] && (in[app] || in[id]) {
					in[app], in[id] = true, true
				}
			}
		}
	}
	return sortedKeys(in)
}

// appliersOf are the tool objects that applied effect, its owners or
// the Helm release that deploys them.
func (v *view) appliersOf(effect inventory.EntityID) []inventory.EntityID {
	unit := effect
	if pod, ok := v.podOf(effect); ok {
		unit = pod
	}
	units := append([]inventory.EntityID{unit},
		rootcause.OwnerChain(v.s.Model, unit)...)
	for _, u := range slices.Clone(units) {
		units = append(units, v.s.Model.Related(
			u, inventory.DeployedBy, inventory.Outgoing)...)
	}
	var out []inventory.EntityID
	for _, u := range units {
		out = append(out, v.s.Model.Related(
			u, inventory.Applies, inventory.Incoming)...)
	}
	return out
}

// followsApplied reports a tool object whose failure restates that of
// effect. An Application must be only Degraded: a failed sync or
// comparison is a fact of its own. A HelmRelease follows its release,
// or a failure that says its wait for the workloads ran out.
func (v *view) followsApplied(app, effect inventory.EntityID) bool {
	ready := kube.ConditionKey("Ready")
	text := func(name string) string {
		a, _ := v.s.Model.Attribute(app, name)
		return a.Value.AsText()
	}
	if app.Kind == "application" {
		for _, kind := range []string{
			"ComparisonError", "InvalidSpecError", "SyncError"} {
			if text(kube.ConditionKey(kind)) == "True" {
				return false
			}
		}
		return text(ready+kube.AttrConditionReason) == "Degraded"
	}
	if effect.Kind == kube.KindHelmRelease && effect.Group == "" {
		return true
	}
	message := strings.ToLower(text(ready + kube.AttrConditionMessage))
	return slices.ContainsFunc(summaryOfApplied, func(word string) bool {
		return strings.Contains(message, word)
	})
}
