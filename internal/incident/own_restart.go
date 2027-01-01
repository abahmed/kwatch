package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ownCleanRestart reports an incident whose failing members, all of
// kwatch's own workload, are only containers in back-off whose last run
// ended with exit code 0 (or are its consequences: not ready, not
// available), while kwatch started less than OwnStartWindow ago. kwatch
// ends that way to apply a changed configuration, and the kubelet backs
// off when that happens twice in a few minutes. A crash ends with
// another code, and a kill by the liveness probe has its own reason:
// both alert as usual.
func (m *Manager) ownCleanRestart(p *Incident, now time.Time) bool {
	if m.started.IsZero() || !now.Before(m.started.Add(OwnStartWindow)) {
		return false
	}
	found := false
	for _, s := range p.Members {
		if s.Advisory {
			continue
		}
		if s.Entity.Namespace != m.cfg.OwnNamespace || !m.own(s.Entity) {
			return false
		}
		if ownStartConsequences[s.Reason] {
			continue
		}
		if s.Reason != reasons.CrashLoopBackOff || !m.endedClean(s.Entity) {
			return false
		}
		found = true
	}
	return found
}

// endedClean reports a container whose last run ended with exit code 0.
func (m *Manager) endedClean(id inventory.EntityID) bool {
	if m.model == nil {
		return false
	}
	e, ok := m.model.Entity(id)
	if !ok {
		return false
	}
	code, ok := e.Attribute(kube.AttrLastExitCode)
	if !ok {
		return false
	}
	number, ok := code.Value.AsNumber()
	return ok && number == 0
}
