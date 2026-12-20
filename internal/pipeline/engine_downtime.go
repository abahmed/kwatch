package pipeline

import (
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/inventory"
)

// reconcileDowntime applies pending observations, then records every tracked
// object that changed while kwatch was down as a change. It runs on the
// pipeline goroutine, so the changes are applied directly: queueing them
// through Submit could wait on a full queue only this goroutine drains.
func (e *Engine) reconcileDowntime() {
	if e.storage.reconciled {
		return
	}
	e.storage.reconciled = true
	e.announcer.collect.Startup.OpenWindow(e.deps.Clock.Now())
	e.deps.Incidents.ExtendGrace(e.deps.Clock.Now().Add(restoreGrace))
	e.deps.Incidents.SettleGrace(e.deps.Clock.Now().Add(restoreSettle))
	// Split before draining: a kind synced now has submitted its list.
	compare, carried := splitSaved(e.storage.saved, e.deps.Synced)
	e.storage.saved, e.storage.carried = nil, carried
	e.dirty = append(e.dirty, e.drain()...)
	changes := e.downtimeChanges(compare)
	e.dirty = append(e.dirty, e.applyChanges(changes)...)
	e.dirty = append(e.dirty, e.applyEdits(changes)...)
	e.reportGap(changes)
}

// applyEdits records the edits made before kwatch started that no
// change covers (EditedBeforeStart). found are the downtime changes
// already applied. They are not a gap: the gap report does not list
// them.
func (e *Engine) applyEdits(
	found []inventory.Observation,
) []inventory.EntityID {
	edits := EditedBeforeStart(e.deps.Model, found, e.deps.Synced,
		e.deps.Clock.Now())
	if len(edits) == 0 {
		return nil
	}
	klog.InfoS("pipeline: edits made before kwatch started",
		"component", "pipeline", "count", len(edits))
	return e.apply(edits)
}
