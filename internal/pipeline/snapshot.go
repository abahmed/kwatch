package pipeline

import (
	"time"

	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// snapshot is what root cause explains at now: the model, the active
// findings.
func (e *Engine) snapshot(now time.Time) explain.Snapshot {
	s := explain.NewSnapshot(e.deps.Model, e.activeFindings(),
		e.deps.Synced, now)
	s.Started = e.started
	if e.deps.Resynced != nil {
		s.Resynced = e.deps.Resynced()
	}
	s.NoLogLines = e.deps.NoLogLines
	return s
}
