package pipeline

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// observeResult hands what the detectors found for id to the tracker. A
// detector that panicked is unknown, not silent: the entity keeps the
// findings that detector raised before, while the other detectors'
// results apply as usual. The registry asks for another evaluation.
// Nothing begins or ends for an entity whose watch is stale.
//
// Findings held over a kind kwatch cannot verify are noted with the
// incidents, which say so once the hold lasts (incident.NoteHeld).
func (e *Engine) observeResult(
	now time.Time, id inventory.EntityID, result detection.Evaluation,
) []detection.Transition {
	current := result.Findings
	// An evaluation that could not run fully proves nothing cleared: a
	// detector panicked, or one needed a kind not synced yet (for all its
	// findings or for some reasons). A gone entity's findings still
	// clear.
	unsynced := (len(result.UnsyncedBy) > 0 ||
		len(result.UnsureReasons) > 0) && e.deps.Model.Exists(id)
	if len(result.Panicked) > 0 || unsynced {
		current = result.Keeping(e.tracker.Active(id))
	}
	if result.Stale {
		current = e.tracker.Active(id)
	}
	e.deps.Incidents.NoteHeld(id,
		(unsynced || result.Stale) &&
			len(current) > len(result.Findings), now)
	return e.restate(e.tracker.Observe(id, current))
}

// restate hands the findings whose numbers alone moved
// (detection.Restated) to the incidents, which replace their copies
// without a solve, and returns the other transitions: a growing restart
// count is no reason to explain the cluster again.
func (e *Engine) restate(
	all []detection.Transition,
) []detection.Transition {
	out := all[:0]
	var moved []detection.Finding
	for _, t := range all {
		if t.Kind == detection.Restated {
			moved = append(moved, t.Finding)
			continue
		}
		out = append(out, t)
	}
	e.deps.Incidents.Restate(moved)
	return out
}
