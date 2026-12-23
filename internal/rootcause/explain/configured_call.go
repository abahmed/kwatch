package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// configuredCall is the Service a failed call's text names in words
// only ("redis connection failed: Connection refused"): one the pod's
// own configuration calls. The words are weaker than a host, so it is
// read only while that Service has no ready endpoint to answer with.
func (v *view) configuredCall(
	lower string, class detection.Mode, text string, pod inventory.EntityID,
) (clusterCall, bool) {
	entity, ok := v.s.Model.Entity(pod)
	if !ok {
		return clusterCall{}, false
	}
	for _, ref := range kube.ServiceCalls(entity) {
		v.gate(pod, ref.Service)
		if namedIn([]string{lower}, ref.Service.Name) &&
			v.s.Model.Exists(ref.Service) && !v.aliasService(ref.Service) &&
			v.noReadyEndpoints(ref.Service) {
			return clusterCall{service: ref.Service, port: ref.Port,
				class: class, line: text}, true
		}
	}
	return clusterCall{}, false
}
