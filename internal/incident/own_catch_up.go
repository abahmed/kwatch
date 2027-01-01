package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ownCatchUps are what a new replica of kwatch shows while its copy of
// the leader's state catches up: it answers its readiness probe with
// 503 until then, so it is not ready. A first sync takes a minute or a
// few, at every rolling update and scale-up, and is never news.
var ownCatchUps = map[string]bool{
	reasons.ReadinessProbeFailed: true,
	reasons.ContainersNotReady:   true,
}

// ownCatchUpConsequences are what that does to kwatch's workload.
var ownCatchUpConsequences = map[string]bool{
	reasons.DeploymentUnavailable: true,
	reasons.StsUnavailable:        true,
}

// ownCatchUp reports an incident whose failing members, all of kwatch's
// own workload, are only replicas created less than OwnStartWindow ago
// that are not ready yet, and what that does to their workload. An
// older replica not ready, or a new one still not ready after the
// window, alerts as usual.
func (m *Manager) ownCatchUp(p *Incident, now time.Time) bool {
	ns := m.cfg.OwnNamespace
	found := false
	for _, s := range p.Members {
		if s.Advisory {
			continue
		}
		if s.Entity.Namespace != ns || !m.own(s.Entity) {
			return false
		}
		switch {
		case ownCatchUps[s.Reason]:
			if !m.newReplica(s.Entity, now) {
				return false
			}
			found = true
		case !ownCatchUpConsequences[s.Reason]:
			return false
		}
	}
	return found
}

// newReplica reports a pod, or a container of one, created less than
// OwnStartWindow before now.
func (m *Manager) newReplica(id inventory.EntityID, now time.Time) bool {
	if id.Kind == kube.KindContainer && m.model != nil {
		pods := m.model.Related(id, inventory.PartOf, inventory.Outgoing)
		if len(pods) == 0 {
			return false
		}
		id = pods[0]
	}
	if id.Kind != kube.KindPod {
		return false
	}
	made := m.madeAt(id)
	return !made.IsZero() && now.Before(made.Add(OwnStartWindow))
}
