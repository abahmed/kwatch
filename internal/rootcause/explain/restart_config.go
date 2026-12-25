package explain

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A restart ("kubectl rollout restart", Reloader) changes nothing the
// new pods run with, except that they read their ConfigMaps and Secrets
// again. When one of those was edited shortly before, the edit is the
// change and the restart only loaded it.

// ModeLoadedByRestart is a ConfigMap or Secret whose edit a restart
// loaded into the pods that fail.
const ModeLoadedByRestart detection.Mode = "Changed.LoadedByRestart"

// restartLoadWindow is how long before the restart an edit may be made
// and still be what the restart was for.
const restartLoadWindow = 30 * time.Minute

// OnlyRestarts reports a change that did nothing but restart the pods.
func OnlyRestarts(change inventory.Change) bool {
	return reachOf(change) == reachRestart
}

// onlyLoadedConfig reports a restart of the workload that loaded an
// edited config of its pods: the restart is not what broke them.
func (v *view) onlyLoadedConfig(
	workload inventory.EntityID, change inventory.Change,
) bool {
	if !OnlyRestarts(change) {
		return false
	}
	for _, pod := range sampleIDs(v.ownedPods(workload)) {
		for _, config := range v.s.Model.Related(
			pod, inventory.References, inventory.Outgoing) {
			if v.editedBefore(config, change.At) {
				return true
			}
		}
	}
	return false
}

// restartMetOutage reports a restart after which effect fails on a call
// to a Service that has no ready endpoint: the new pods run what the old
// ones did and only found the dependency down. While kwatch may not read
// what tells whether a Service has endpoints, a failed connection is not
// blamed on the restart either.
func (v *view) restartMetOutage(
	effect inventory.EntityID, change inventory.Change,
) bool {
	if !OnlyRestarts(change) {
		return false
	}
	if hidden := v.hiddenCallKinds(); len(hidden) > 0 &&
		v.failsToConnect(effect) {
		v.unverified[effect] = rootcause.MergeUnverified(
			v.unverified[effect], hidden)
		return true
	}
	call, ok := v.clusterCallOf(effect)
	return ok && v.noReadyEndpoints(call.service)
}

// failsToConnect reports a failure whose words, or for a workload those of
// its failing pods, say that a connection was not made.
func (v *view) failsToConnect(effect inventory.EntityID) bool {
	pods := sampleIDs(v.ownedPods(effect))
	if pod, ok := v.unitOf(effect); ok {
		pods = []inventory.EntityID{pod}
	}
	ids := []inventory.EntityID{effect}
	for _, pod := range pods {
		v.gate(effect, pod)
		ids = append(ids, v.s.Model.Related(pod, inventory.PartOf,
			inventory.Incoming)...)
	}
	return slices.ContainsFunc(ids, func(id inventory.EntityID) bool {
		return connectionFailure.MatchString(strings.ToLower(v.text(id)))
	})
}

// loadedByRestart reports a config whose edit the newest restart of the
// effect's workload loaded.
func (v *view) loadedByRestart(config, effect inventory.EntityID) bool {
	if v.hasMode(effect, loggedCalls) {
		return slices.Contains(v.partlyLoadedConfigs(effect), config)
	}
	pod, ok := v.unitOf(effect)
	if !ok {
		return false
	}
	entity, ok := v.s.Model.Entity(pod)
	if !ok {
		return false
	}
	created := attributeTime(entity, kube.AttrCreated)
	for _, change := range v.changesOf(rootcause.TopOwner(v.s.Model, pod)) {
		if OnlyRestarts(change) && v.editedBefore(config, change.At) &&
			!created.Before(change.At.Add(-TemporalSlack)) {
			return true
		}
	}
	return false
}

// partlyLoadedConfigs are the ConfigMaps and Secrets of a workload that
// some of its pods started before the last edit of, and some after: the
// pods run different content although their template is one.
func (v *view) partlyLoadedConfigs(
	workload inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, pod := range sampleIDs(v.ownedPods(workload)) {
		for _, config := range v.s.Model.Related(
			pod, inventory.References, inventory.Outgoing) {
			if newer, older := v.podsByEdit(workload, config); newer != nil &&
				older > 0 && !slices.Contains(out, config) {
				out = append(out, config)
			}
		}
	}
	return out
}

// podsByEdit splits the workload's pods by the config's last edit: those
// created since, within restartLoadWindow of it, and how many are older.
func (v *view) podsByEdit(
	workload, config inventory.EntityID,
) (newer []inventory.EntityID, older int) {
	for _, pod := range v.ownedPods(workload) {
		entity, ok := v.s.Model.Entity(pod)
		if !ok {
			continue
		}
		if v.editedBefore(config, attributeTime(entity, kube.AttrCreated)) {
			newer = append(newer, pod)
		} else {
			older++
		}
	}
	return newer, older
}

// scorePartlyLoaded says which of a workload's pods have read the
// edited config, when its log says its calls fail since.
func scorePartlyLoaded(v *view, c *candidate) outcome {
	for _, effect := range c.others() {
		if !v.hasMode(effect, loggedCalls) ||
			!slices.Contains(v.partlyLoadedConfigs(effect), c.id) {
			continue
		}
		newer, older := v.podsByEdit(effect, c.id)
		return outcome{weight: ConfigVersionWeight,
			code:  rootcause.ProofPartlyLoaded,
			count: len(newer), total: older, fields: []string{newer[0].Name},
			text: "only some of the pods have started since the edit"}
	}
	return outcome{}
}

// editedBefore reports a ConfigMap or Secret edited in the
// restartLoadWindow before at. A later edit, such as putting the value
// back, does not undo that the restart loaded this one.
func (v *view) editedBefore(config inventory.EntityID, at time.Time) bool {
	if config.Kind != kube.KindConfigMap && config.Kind != kube.KindSecret {
		return false
	}
	return slices.ContainsFunc(v.changesOf(config),
		func(change inventory.Change) bool {
			return !change.At.After(at.Add(TemporalSlack)) &&
				at.Sub(change.At) <= restartLoadWindow
		})
}

// scoreRestartedMemory rejects a memory limit as too low when the pods
// lived within it until a restart loaded an edited config: what the
// config holds uses the memory, and raising the limit only delays it.
func scoreRestartedMemory(v *view, c *candidate) outcome {
	if c.bestMatch().match.row.Name != memoryLimitRow {
		return outcome{}
	}
	workload := rootcause.TopOwner(v.s.Model, c.id)
	for _, change := range v.changesOf(workload) {
		if v.onlyLoadedConfig(workload, change) {
			return outcome{veto: "the limit was enough until a restart " +
				"loaded an edited config"}
		}
	}
	return outcome{}
}

func init() {
	scorers = append(scorers, scorer{"restarted-memory",
		scoreRestartedMemory}, scorer{"partly-loaded", scorePartlyLoaded})
}
