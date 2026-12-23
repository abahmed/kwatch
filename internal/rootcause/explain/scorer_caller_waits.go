package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// CallerWaitsWeight is the support a missing object gets when a caller
// fails on the Service whose pods wait for that object.
const CallerWaitsWeight = 0.05

// scoreCallerWaits says how a missing object reaches a workload that does
// not use it: the workload calls a Service, and the Service's pods wait
// for the object.
func scoreCallerWaits(v *view, c *candidate) outcome {
	if c.bestMatch().match.causeMode != ModeMissing {
		return outcome{}
	}
	for _, effect := range c.others() {
		chain := c.covers[effect].chain
		at := slices.IndexFunc(chain, func(id inventory.EntityID) bool {
			return slices.Contains(kube.WorkloadKinds, v.anchorOf(id).Kind)
		})
		caller := v.anchorOf(effect)
		if at < 1 || v.anchorOf(chain[at]) == caller {
			continue
		}
		call, ok := v.clusterCallOf(effect)
		if !ok || !v.noReadyEndpoints(call.service) || !slices.Contains(
			v.backendOwners(call.service), v.anchorOf(chain[at])) {
			continue
		}
		waits := chain[at-1]
		return outcome{weight: CallerWaitsWeight,
			code: rootcause.ProofCallerWaits,
			fields: []string{caller.Name, call.service.Name,
				string(waits.Kind), waits.Name},
			text: "the pods behind the Service it calls wait for it"}
	}
	return outcome{}
}

func init() {
	scorers = append(scorers, scorer{"caller-waits", scoreCallerWaits})
}
