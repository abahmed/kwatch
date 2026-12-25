package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A Service whose requests are slow is explained only by a fact read
// beside it (kube.SlowCauses). A caller of a slow Service has that
// Service's facts, so both are one incident at the origin.

// slowRule is one kind of fact as a rule.
func slowRule(kind, says, about string, prior float64) Rule {
	return Rule{
		Row: Row{
			Name:  "slow-" + kind,
			Cause: Side{Group: AnyGroup, Kind: AnyKind},
			Link:  LinkBacks,
			Effect: Side{Kind: kube.KindService,
				Modes: []detection.Mode{detection.ModeRequestsSlow}},
			Prior: prior, Stated: true,
		},
		When: func(v *view, cause, effect inventory.EntityID) bool {
			return slices.Contains(kube.SlowCauses(v.s.Model, effect),
				kube.SlowCause{Kind: kind, Entity: cause})
		},
		Says: says, About: about,
	}
}

var slowRules = []Rule{
	slowRule(kube.SlowCPU, "is held back at its CPU limit",
		"a resource limit", 0.85),
	slowRule(kube.SlowNode, "stalls the workloads on it",
		"a node problem", 0.75),
	slowRule(kube.SlowRelease, "was released shortly before",
		"a recent rollout", 0.55),
}

// slowHops lead from a slow Service to the objects its facts are read
// from.
func (v *view) slowHops(id inventory.EntityID) []hop {
	if !v.hasMode(id, []detection.Mode{detection.ModeRequestsSlow}) {
		return nil
	}
	var out []hop
	for _, c := range kube.SlowCauses(v.s.Model, id) {
		v.gate(id, c.Entity)
		out = append(out, hop{link: LinkBacks, to: c.Entity})
	}
	return out
}

// serviceHops are the dependencies only a Service has.
func (v *view) serviceHops(id inventory.EntityID) []hop {
	return slices.Concat(v.backendHops(id), v.webhookHops(id),
		v.gatewayHops(id), v.slowHops(id))
}
