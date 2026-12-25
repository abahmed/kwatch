package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// optionalFor reports an object that every pod of effect that reads it
// marks optional. Such a pod starts without it by its author's word, so
// that it does not exist explains nothing; that it was edited or deleted
// still may.
func (v *view) optionalFor(id, effect inventory.EntityID) bool {
	pods := []inventory.EntityID{effect}
	if pod, ok := v.podOf(effect); ok {
		pods[0] = pod
	} else {
		pods = rootcause.OwnedPods(v.s.Model, effect)
	}
	optional := false
	for _, pod := range pods {
		entity, ok := v.s.Model.Entity(pod)
		if !ok {
			continue
		}
		if !kube.OptionalReference(entity, id) {
			return false
		}
		optional = true
	}
	return optional
}
