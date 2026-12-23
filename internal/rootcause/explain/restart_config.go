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

// onlyRestarts reports a change that did nothing but restart the pods.
func onlyRestarts(change inventory.Change) bool {
	for _, field := range change.Fields {
		if !strings.HasPrefix(field.Path, "template.restartedAt") &&
			!strings.HasPrefix(field.Path, "template.reloadedFrom") {
			return false
		}
	}
	return len(change.Fields) > 0
}

// onlyLoadedConfig reports a restart of the workload that loaded an
// edited config of its pods: the restart is not what broke them.
func (v *view) onlyLoadedConfig(
	workload inventory.EntityID, change inventory.Change,
) bool {
	if !onlyRestarts(change) {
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

// onlyReloaded reports a workload whose newest release is a restart that
// loaded an edited config: that it restarts more than before then says
// again what its pods show.
func (v *view) onlyReloaded(workload inventory.EntityID) bool {
	var newest inventory.Change
	for _, change := range v.changesOf(workload) {
		if change.At.After(newest.At) {
			newest = change
		}
	}
	return v.onlyLoadedConfig(workload, newest)
}

// restartMetOutage reports a restart after which effect fails on a call
// to a Service that has no ready endpoint: the new pods run what the old
// ones did and only found the dependency down.
func (v *view) restartMetOutage(
	effect inventory.EntityID, change inventory.Change,
) bool {
	if !onlyRestarts(change) {
		return false
	}
	call, ok := v.clusterCallOf(effect)
	return ok && v.noReadyEndpoints(call.service)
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
		if onlyRestarts(change) && v.editedBefore(config, change.At) &&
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

// editedBefore reports a ConfigMap or Secret last edited in the
// restartLoadWindow before at.
func (v *view) editedBefore(config inventory.EntityID, at time.Time) bool {
	if config.Kind != kube.KindConfigMap && config.Kind != kube.KindSecret {
		return false
	}
	edited := v.latestChange(config)
	return !edited.IsZero() && !edited.After(at.Add(TemporalSlack)) &&
		at.Sub(edited) <= restartLoadWindow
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
