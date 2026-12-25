package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// readsConfig reports a failure whose pods read a ConfigMap or Secret.
func (v *view) readsConfig(effect inventory.EntityID) bool {
	pods := sampleIDs(v.ownedPods(effect))
	if pod, ok := v.unitOf(effect); ok {
		pods = []inventory.EntityID{pod}
	}
	return slices.ContainsFunc(pods, func(pod inventory.EntityID) bool {
		return slices.ContainsFunc(v.s.Model.Related(pod,
			inventory.References, inventory.Outgoing),
			func(id inventory.EntityID) bool {
				return id.Kind == kube.KindConfigMap ||
					id.Kind == kube.KindSecret
			})
	})
}

// onlyRestarted reports a failure whose pods read a config and whose
// workload was only restarted by its newest change.
func (v *view) onlyRestarted(effect inventory.EntityID) bool {
	if !v.readsConfig(effect) {
		return false
	}
	workload := effect
	if pod, ok := v.unitOf(effect); ok {
		workload = rootcause.TopOwner(v.s.Model, pod)
	}
	var newest inventory.Change
	for _, change := range v.changesOf(workload) {
		if change.At.After(newest.At) {
			newest = change
		}
	}
	return OnlyRestarts(newest)
}

// ownServiceDown reports a Service that has no backend because the pods
// blamed for it fail: it shows that they do, not why.
func ownServiceDown(row string, effect inventory.EntityID) bool {
	return row == RuleBackendsFailing && effect.Kind == kube.KindService
}

// callsBrokenBy reports a caller covered because a workload it calls
// fails, by a candidate that is that workload and that only a restart
// explains: the caller proves the outage, not what the restart loaded.
func (v *view) callsBrokenBy(c *candidate, row string) bool {
	return backendRows[row] && slices.ContainsFunc(c.direct(),
		func(effect inventory.EntityID) bool {
			return c.covers[effect].match.row.Name == RuleRollout &&
				v.onlyRestarted(effect)
		})
}

// metricsBackendFails reports an autoscaler whose metrics API is served by
// pods that all fail and read a config: the API only shows that they do.
func (v *view) metricsBackendFails(inventory.EntityID) bool {
	for _, api := range v.metricsAPIHops() {
		for _, service := range v.s.Model.Related(api.to,
			inventory.Serves, inventory.Outgoing) {
			pods := sampleIDs(sortedKeys(v.selected(service)))
			if len(pods) > 0 && !slices.ContainsFunc(pods,
				func(pod inventory.EntityID) bool {
					return !v.unitFailing(pod)
				}) {
				return true
			}
		}
	}
	return false
}
