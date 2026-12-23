package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// scoreAsksForMissing rejects a release as the cause of pods that cannot
// start for want of a Secret or ConfigMap that does not exist: the
// release asked for it, and what is wrong is that it is not there. Told
// as two causes they would only make each other look doubtful.
func scoreAsksForMissing(v *view, c *candidate) outcome {
	if !slices.Contains(kube.WorkloadKinds, c.id.Kind) ||
		len(v.changesOf(c.id)) == 0 {
		return outcome{}
	}
	missing := inventory.EntityID{}
	for _, effect := range c.others() {
		pod, ok := v.unitOf(effect)
		if !ok {
			return outcome{}
		}
		config, ok := v.lacksConfig(pod)
		if !ok {
			return outcome{}
		}
		missing = config
	}
	if missing.Name == "" {
		return outcome{}
	}
	return outcome{veto: "the release only asks for " +
		string(missing.Kind) + " " + missing.Name + ", which does not exist"}
}

// lacksConfig is the missing Secret or ConfigMap a pod's own error names
// and its spec asks for.
func (v *view) lacksConfig(
	pod inventory.EntityID,
) (inventory.EntityID, bool) {
	for _, id := range v.s.Model.Related(
		pod, inventory.References, inventory.Outgoing) {
		if id.Kind != kube.KindSecret && id.Kind != kube.KindConfigMap ||
			v.s.Model.Exists(id) || !v.s.synced(id.Kind) ||
			!v.s.verifiable(id.Kind) {
			continue
		}
		for _, f := range v.unitFindingsIn(pod, configModes) {
			if namedIn(v.evidenceTexts(f), id.Name) {
				return id, true
			}
		}
	}
	return inventory.EntityID{}, false
}

func init() {
	scorers = append(scorers, scorer{"asks-for-missing",
		scoreAsksForMissing})
}
