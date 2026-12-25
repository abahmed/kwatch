package pipeline

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// servicesLosing are the Services that select a pod about to leave the
// model. A Service is judged by the ports its pods declare: the last pod
// that had the port it targets takes the port along, and the
// EndpointSlice was already updated by then.
func (e *Engine) servicesLosing(
	o inventory.Observation,
) []inventory.EntityID {
	if o.Kind != inventory.Gone || o.Entity.Kind != kube.KindPod {
		return nil
	}
	return kube.SelectingServices(e.deps.Model, o.Entity)
}
