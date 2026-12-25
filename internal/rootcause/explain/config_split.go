package explain

import (
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// SplitConfig is a split by a ConfigMap or Secret the pods read: every
// failing pod started after its last edit and every healthy one before.
// A running pod keeps the values it started with, so the healthy pods may
// only be the ones that have not read the edit yet.
const SplitConfig = "config edit"

// configSplit is the edited object, the one edited last first, that
// cleanly separates the failing pods from the healthy ones.
func (v *view) configSplit(
	failing, healthy []inventory.EntityID,
) (SplitDifference, bool) {
	edits := v.readEdits(failing[0])
	ids := make([]inventory.EntityID, 0, len(edits))
	for id := range edits {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if a, b := edits[ids[i]], edits[ids[j]]; !a.Equal(b) {
			return a.After(b)
		}
		return ids[i].String() < ids[j].String()
	})
	for _, id := range ids {
		if v.allStarted(failing, id, edits[id], true) &&
			v.allStarted(healthy, id, edits[id], false) {
			return SplitDifference{Attribute: SplitConfig,
				Failing: id.Name, Owner: string(id.Kind)}, true
		}
	}
	return SplitDifference{}, false
}

// readEdits are the last edits of the ConfigMaps and Secrets pod reads.
func (v *view) readEdits(
	pod inventory.EntityID,
) map[inventory.EntityID]time.Time {
	out := map[inventory.EntityID]time.Time{}
	for _, id := range v.s.Model.Related(
		pod, inventory.References, inventory.Outgoing,
	) {
		if id.Kind != kube.KindConfigMap && id.Kind != kube.KindSecret {
			continue
		}
		edited, ok := v.s.Model.Attribute(id, kube.AttrDataEdited)
		if !ok {
			continue
		}
		if at := edited.Value.AsTime(); !at.IsZero() {
			out[id] = at
		}
	}
	return out
}

// allStarted reports pods that all read id and whose containers all last
// started after its edit, or all before it. One whose start is unknown
// says nothing.
func (v *view) allStarted(
	pods []inventory.EntityID, id inventory.EntityID, edited time.Time,
	after bool,
) bool {
	for _, pod := range pods {
		started, ok := v.s.Model.Attribute(pod, kube.AttrContainersStarted)
		if !ok {
			return false
		}
		at := started.Value.AsTime()
		if _, reads := v.readEdits(pod)[id]; !reads || at.IsZero() ||
			at.After(edited) != after {
			return false
		}
	}
	return true
}
