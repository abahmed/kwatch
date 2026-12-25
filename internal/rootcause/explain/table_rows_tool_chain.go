package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Rows read from the tools' data (inventory/kube/tools.go), one set per
// kind a tool names, so a tool added there is explained without a row
// of its own.

// toolFailModes are the modes of a tool's object that fails: it reports
// a condition that is not met, or it is not reconciled.
var toolFailModes = []detection.Mode{
	detection.ModeCondition, detection.ModeNotReconciling}

// toolChainRows are the rows of the dependencies and the controllers of
// the tools.
var toolChainRows = concatRows(usesRows(kube.Tools),
	controllerRows(kube.Tools))

// usesRows say that an object a tool's object depends on (an issuer, a
// store, a source), when it fails or does not exist, explains the tool
// object that fails, and the pods that cannot start for want of what
// the tool object makes.
func usesRows(tools []kube.Tool) []Row {
	var out []Row
	for _, tool := range tools {
		for _, use := range tool.Uses {
			effect := Side{Group: kube.GroupFor(tool.Group),
				Kind: use.Kind, Modes: toolFailModes}
			effects := []Side{effect}
			if makesObjects(tool, use.Kind) {
				effects = append(effects, producedPods())
			}
			for _, target := range use.Targets {
				// A custom object reports a failure it cannot name by
				// its conditions: Degraded as well as Failing.
				cause := Side{Group: kube.GroupFor(use.GroupOf(tool)),
					Kind: target, Modes: toolFailModes}
				missing := cause
				missing.Modes = []detection.Mode{ModeMissing}
				for _, e := range effects {
					out = append(out, Row{Name: RuleToolDependencyFailing,
						Cause: cause, Link: LinkUses, Effect: e,
						Prior: toolChainPrior},
						Row{Name: RuleToolDependencyMissing,
							Cause: missing, Link: LinkUses, Effect: e,
							Prior: toolChainPrior})
				}
			}
		}
	}
	return out
}

// toolChainPrior ranks a tool's shared dependency or controller above
// the tool object's own failure (producer-failing, 0.8): it is what
// every object that fails the same way has in common.
const toolChainPrior = 0.85

// producedPods are the pods that cannot start for want of a Secret.
func producedPods() Side {
	return podSide(append([]detection.Mode{detection.ModeImagePull},
		configModes...)...)
}

// makesObjects reports a kind of tool that makes the object others
// wait for (Product).
func makesObjects(tool kube.Tool, kind inventory.Kind) bool {
	return slices.ContainsFunc(tool.Products,
		func(p kube.Product) bool { return p.Kind == kind })
}

// controllerRows say that a failing controller workload of a tool
// explains the objects of the tool that fail or are not reconciled,
// and, for a tool that makes objects, the pods waiting for them.
func controllerRows(tools []kube.Tool) []Row {
	var out []Row
	seen := map[string]bool{}
	for _, tool := range tools {
		if len(tool.Controllers) == 0 || seen[tool.Group] {
			continue
		}
		seen[tool.Group] = true
		effects := []Side{{Group: kube.GroupFor(tool.Group),
			Kind: AnyKind, Custom: true, Modes: toolFailModes}}
		if len(tool.Products) > 0 {
			effects = append(effects, producedPods())
		}
		for _, kind := range []inventory.Kind{
			kube.KindDeployment, kube.KindStatefulSet} {
			for _, e := range effects {
				out = append(out, Row{Name: RuleToolControllerDown,
					Cause: Side{Kind: kind,
						Health: []detection.Health{detection.Failing}},
					Link: LinkManages, Effect: e, Prior: toolChainPrior})
			}
		}
	}
	return out
}

// toolNotMissing reports an object of a tool that is not known to be
// missing, or whose absence is not why what names it fails: its kind is
// not read, or a failing object that names it gives a reason of its own.
func (v *view) toolNotMissing(id inventory.EntityID) bool {
	if id.Group == "" || !kube.ToolGroup(id.Group) {
		return false
	}
	if !v.s.verifiable(id.Kind) {
		return true
	}
	for _, user := range v.s.Model.Related(
		id, inventory.References, inventory.Incoming,
	) {
		made := inventory.EntityID{Kind: kube.KindSecret}
		for _, f := range v.s.Findings[user] {
			if unhealthy(f) && anyModeMatches(toolFailModes, f.Mode) &&
				ownReason(f, made, []inventory.EntityID{id}) {
				return true
			}
		}
	}
	return false
}

// makerLacks reports a failing tool object that names a tool object
// which does not exist, and gives no other reason for its failure.
func (v *view) makerLacks(maker inventory.EntityID) bool {
	if !slices.ContainsFunc(v.s.Findings[maker],
		func(f detection.Finding) bool {
			return unhealthy(f) && anyModeMatches(toolFailModes, f.Mode)
		}) {
		return false
	}
	return slices.ContainsFunc(v.s.Model.Related(
		maker, inventory.References, inventory.Outgoing),
		func(to inventory.EntityID) bool {
			return to.Group != "" && kube.ToolGroup(to.Group) &&
				!v.s.Model.Exists(to) && !v.toolNotMissing(to)
		})
}

// producerLacks reports a Secret that does not exist whose maker waits
// for a tool object which does not exist either (makerLacks).
func (v *view) producerLacks(id inventory.EntityID) bool {
	return slices.ContainsFunc(v.producerHops(id), func(h hop) bool {
		return v.makerLacks(h.to)
	})
}
