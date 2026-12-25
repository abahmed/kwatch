package pipeline

import (
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/inventory"
)

// apply folds observations into the model and returns the touched entities,
// each once.
func (e *Engine) apply(
	observations []inventory.Observation,
) []inventory.EntityID {
	seen := make(map[inventory.EntityID]bool)
	var dirty []inventory.EntityID
	for _, observation := range observations {
		moved := e.moves(observation)
		// Read first: a pod that is gone selects nothing any more.
		services := e.servicesLosing(observation)
		update, err := e.links.apply(e.deps.Model, observation)
		if err != nil {
			klog.V(2).InfoS("pipeline: observation rejected", "error", err,
				"entity", observation.Entity.String())
			continue
		}
		e.storage.history.observed(observation)
		if moved {
			e.moved.add(observation.Entity)
			for _, id := range movedWith(observation) {
				e.moved.add(id)
			}
		}
		touched := update.Touched
		touched = append(touched, e.readers(observation, update)...)
		touched = append(touched, services...)
		for _, id := range touched {
			if !seen[id] {
				seen[id] = true
				dirty = append(dirty, id)
			}
		}
	}
	return dirty
}
