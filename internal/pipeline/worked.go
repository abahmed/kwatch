package pipeline

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// worked remembers that a workload worked when an observed container
// shows a last run of incident.WorkingRun or longer. The next crash
// overwrites that run in the pod's status, so it is kept when seen.
func (h *historyRecorder) worked(o inventory.Observation) {
	if o.Kind != inventory.Observed || o.Entity.Kind != kube.KindContainer {
		return
	}
	started, ok := h.model.Attribute(o.Entity, kube.AttrLastStarted)
	finished, has := h.model.Attribute(o.Entity, kube.AttrLastFinished)
	if !ok || !has {
		return
	}
	end := finished.Value.AsTime()
	if end.Sub(started.Value.AsTime()) < incident.WorkingRun {
		return
	}
	for _, pod := range h.model.Related(o.Entity, inventory.PartOf,
		inventory.Outgoing) {
		h.model.MarkWorked(inventory.TopOwner(h.model, pod), end)
	}
}
