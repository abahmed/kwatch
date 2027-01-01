package pipeline

import (
	"slices"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// restoreChanges restores the last day of persisted changes and the
// last-healthy marks into the model, with their original times and
// actors, and pins older changes of the entities of open incidents
// (change_pin.go), with the changes those incidents hold themselves
// (heldChanges). It runs before the sources report, so before the
// changes made while kwatch was down are found. A store without these
// records, such as a state file from an older version, restores
// nothing.
func (h *historyRecorder) restoreChanges() {
	now := h.now()
	var since time.Time
	if !now.IsZero() {
		since = now.Add(-inventory.ChangeRetention)
	}
	restored := 0
	var pinned []inventory.Change
	if store, ok := h.store.(changeStore); ok {
		records, err := store.LoadChanges(since, maxRestoredChanges)
		if err != nil {
			klog.ErrorS(err, "pipeline: restore changes; starting empty",
				"component", "pipeline", "operation", "restore")
		}
		changes := make([]inventory.Change, 0, len(records))
		for _, record := range records {
			changes = append(changes, record.Change)
		}
		// Older changes are pinned up to where this reload starts.
		until := since
		if len(records) >= maxRestoredChanges {
			until = records[0].Change.At
		}
		pinned = h.pinnedChanges(until)
		changes = withSavedCreations(changes, h.savedCreations)
		h.savedCreations = nil
		if h.incidents != nil {
			held := slices.Concat(changes, pinned)
			pinned = append(pinned,
				h.heldChanges(h.incidents.Export(), held)...)
		}
		restored = h.model.RestoreHistory(changes, pinned)
		h.restoreTombstones(records)
	}
	marks := h.restoreHealthy(since)
	if restored > 0 || marks > 0 {
		klog.InfoS("restored change history", "component", "pipeline",
			"operation", "restore", "changes", restored,
			"pinned", len(pinned), "healthyMarks", marks)
	}
}

// restoreHealthy puts the saved last-healthy marks no older than since
// back into the model and returns how many it restored. Past
// maxRestoredHealthy records, those of the workloads the open
// incidents are about go first: a failing workload stops refreshing
// its record, so by age it would be the first left out.
func (h *historyRecorder) restoreHealthy(since time.Time) int {
	store, ok := h.store.(healthyStore)
	if !ok {
		return 0
	}
	saved, err := store.LoadHealthy(0)
	if err != nil {
		klog.ErrorS(err, "pipeline: restore healthy marks; starting empty",
			"component", "pipeline", "operation", "restore")
	}
	saved = boundHealthy(saved, maxRestoredHealthy, h.openWorkload())
	restored := 0
	for key, record := range saved {
		id, ok := inventory.ParseEntityID(key)
		if !ok {
			continue
		}
		h.restoreServed(id, record, h.now())
		if record.Mark.Failing || record.Mark.At.Before(since) {
			continue
		}
		h.model.RestoreHealth(id, record.Mark)
		restored++
	}
	return restored
}

// openWorkload reports the key of an entity the open incidents name, or
// of one in their namespaces (openPinScope); nil without incidents.
func (h *historyRecorder) openWorkload() func(string) bool {
	if h.incidents == nil {
		return nil
	}
	scope := openPinScope(h.incidents.Export())
	return func(key string) bool {
		id, ok := inventory.ParseEntityID(key)
		if !ok {
			return false
		}
		_, named := scope.entities[id]
		_, near := scope.spaces[id.Namespace]
		return named || near
	}
}

// saveHealthy queues a workload's healthy mark for the store, with the
// revision the workload is at.
func (h *historyRecorder) saveHealthy(id inventory.EntityID, at time.Time) {
	if h.writer == nil || !incident.IsWorkload(id.Kind) {
		return
	}
	mark := inventory.HealthMark{At: at, Revision: h.revisionOf(id)}
	h.writer.addHealthy(id, mark)
}

// revisionOf is the revision of a workload, or its template hash, or "".
func (h *historyRecorder) revisionOf(id inventory.EntityID) string {
	entity, ok := h.model.Entity(id)
	if !ok {
		return ""
	}
	for _, name := range []string{kube.AttrRevision, kube.AttrTemplateHash} {
		if attribute, ok := entity.Attribute(name); ok {
			if text := attribute.Value.AsText(); text != "" {
				return text
			}
		}
	}
	return ""
}

// restoreTombstones puts back what the model knew of the objects the
// restored changes deleted: when, and the attributes handed over with
// the deletion.
func (h *historyRecorder) restoreTombstones(records []changeRecord) {
	for _, record := range records {
		if change := record.Change; change.Deleted {
			h.model.RestoreGone(change.Entity, change.At, record.Gone)
		}
	}
}
