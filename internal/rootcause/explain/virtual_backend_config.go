package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A password is kept on both sides of a call. When the server loads a new
// one and its callers keep the old, the server stays healthy and every
// caller is turned away: the edited object is on the server's side only.

func isConfig(id inventory.EntityID) bool {
	return id.Group == "" &&
		(id.Kind == kube.KindSecret || id.Kind == kube.KindConfigMap)
}

// backendConfigHops lead from a caller that is denied to the edited
// ConfigMaps and Secrets the pods behind the called Service loaded.
func (v *view) backendConfigHops(
	effect inventory.EntityID, call clusterCall,
) []hop {
	if call.class != endpointDenied {
		return nil
	}
	var out []hop
	seen := map[inventory.EntityID]bool{}
	for _, pod := range sampleIDs(sortedKeys(v.selected(call.service))) {
		entity, ok := v.s.Model.Entity(pod)
		if !ok {
			continue
		}
		for _, config := range kube.FrozenConfigs(entity) {
			if !seen[config] && v.loadedBefore(entity, config, effect) {
				seen[config] = true
				out = append(out, hop{link: LinkBacks, to: config})
			}
		}
	}
	return out
}

// loadedBefore reports that pod started with an edit of config that came
// before effect began to fail, and that the failing pod does not read
// the same object: then its own copy is what is judged.
func (v *view) loadedBefore(
	pod inventory.Entity, config, effect inventory.EntityID,
) bool {
	changed := v.latestChange(config)
	start := v.startOf(effect)
	if effect.Kind == kube.KindPod {
		// The hop leaves the pod, and its container may be what fails.
		start = v.unitStart(effect)
	}
	if changed.IsZero() || !start.ok ||
		changed.After(start.t.Add(TemporalSlack)) ||
		kube.PodConfigAge(pod, changed) != kube.ConfigAfter {
		return false
	}
	unit, ok := v.unitOf(effect)
	if !ok {
		return true
	}
	caller, ok := v.s.Model.Entity(unit)
	return !ok || !containsID(kube.FrozenConfigs(caller), config)
}

// backendConfigModes is the pseudo mode of such an object.
func (v *view) backendConfigModes(
	id, effect inventory.EntityID, call clusterCall,
) []modeHealth {
	if !isConfig(id) {
		return nil
	}
	for _, hop := range v.backendConfigHops(effect, call) {
		if hop.to == id {
			return pseudoFailing(ModeBackendConfigRejects +
				namedService(call.service))
		}
	}
	return nil
}
