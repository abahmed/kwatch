package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// maxCured bounds the workloads one cure is remembered for.
const maxCured = 8

// Cure is the change a recovery followed, and the workloads it cured.
type Cure struct {
	On        inventory.EntityID
	Workloads []inventory.EntityID
}

// cureOf is what ended p: the change its recovery followed. After an edit
// people restart the workload; the restart is not the cure. Nil when no
// other change came before the recovery.
func cureOf(
	model inventory.Reader, p *Incident, recovered time.Time,
) *Cure {
	change := changeBefore(p, recovered, func(c inventory.Change) bool {
		return !explain.OnlyRestarts(c)
	})
	if change == nil || change.Entity.Kind == kube.KindPod {
		return nil
	}
	cure := &Cure{On: change.Entity}
	// Nothing fails any more, so the impact may be empty: the subject is
	// what the messages were about.
	ids := append([]inventory.EntityID{p.Root, p.Subject}, p.Impact...)
	for _, id := range ids {
		if model != nil && !id.IsZero() {
			if owner := workloadOf(model, id); !owner.IsZero() {
				id = owner
			}
		}
		if IsWorkload(id.Kind) && len(cure.Workloads) < maxCured &&
			!slices.Contains(cure.Workloads, id) {
			cure.Workloads = append(cure.Workloads, id)
		}
	}
	if len(cure.Workloads) == 0 {
		return nil
	}
	return cure
}

// curesKnown are the cures of every failure kwatch still remembers, by
// workload.
func (m *Manager) curesKnown(
	now time.Time,
) map[inventory.EntityID][]explain.Cure {
	out := map[inventory.EntityID][]explain.Cure{}
	add := func(cure *Cure, modes []detection.Mode, at time.Time) {
		if cure == nil || at.IsZero() || now.Sub(at) > RecurrenceWindow {
			return
		}
		for _, id := range cure.Workloads {
			out[id] = append(out[id], explain.Cure{
				On: cure.On, Modes: modes, At: at})
		}
	}
	for _, p := range m.incidents {
		if p.State == Resolved {
			add(p.Recovery.Cure, p.modeList(), p.Resolved)
		}
		for _, o := range p.History {
			add(o.Cure, o.Modes, o.Resolved)
		}
	}
	for _, cures := range out {
		slices.SortFunc(cures, func(a, b explain.Cure) int {
			if c := a.At.Compare(b.At); c != 0 {
				return c
			}
			return inventory.CompareIDs(a.On, b.On)
		})
	}
	return out
}
