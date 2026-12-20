package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/rootcause"
)

// toldRootHold is how long the root of a told cause still counts as
// failing after its last failure was seen: the kubelet retries a pull
// or a start every five minutes at most, and its findings lapse and
// return between two tries.
const toldRootHold = 5 * time.Minute

// stepsDown reports a cause that sits lower on the chain of the cause
// told than it does: its root is an object the told root explains, or
// it blames the same root through a weaker answer (less confidence, no
// change named). A step down is what a failure that lapsed between two
// looks like; a cause that is deeper, or names a change, is evidence.
func stepsDown(told, to *rootcause.CauseRecord) bool {
	if told == nil || to == nil || to.Change != nil {
		return false
	}
	if to.Root != told.Root {
		return slices.Contains(told.Chain, to.Root) &&
			!slices.Contains(to.Chain, told.Root)
	}
	return to.Rule != told.Rule && to.Score < told.Score
}

// toldRootFails reports that the root of the cause told is failing now,
// or was less than toldRootHold ago: one of the failures of p is its
// own, or its workload's, and no symptom of another object.
func (m *Manager) toldRootFails(p *Incident) bool {
	if p.Cause == nil || m.model == nil {
		return false
	}
	for member, s := range p.Members {
		if s.Symptom || s.Advisory {
			continue
		}
		if member.Entity == p.Cause.Root ||
			defaultRoot(m.model, member.Entity) == p.Cause.Root {
			return true
		}
	}
	return false
}

// keepToldCause drops the cause of where when it steps down from the
// cause p told while the told root still fails (or did lately): the
// cause then stays, and only evidence changes it. It also remembers
// when the told root last failed.
func (m *Manager) keepToldCause(
	now time.Time, p *Incident, where placement,
) placement {
	fails := m.toldRootFails(p)
	if fails {
		p.toldRootSeen = now
	}
	where.toldGone = p.Cause != nil && !fails && !p.toldRootSeen.IsZero()
	if where.cause == nil || !stepsDown(p.Cause, where.cause) {
		return where
	}
	if p.toldRootSeen.IsZero() || now.Sub(p.toldRootSeen) > toldRootHold {
		return where
	}
	where.cause = nil
	return where
}

// whyCauseOf is the reason a cause replaced the one told: that the told
// root stopped failing, else new evidence.
func whyCauseOf(recovered bool) string {
	if recovered {
		return whyCauseRecovered
	}
	return whyCauseEvidence
}
