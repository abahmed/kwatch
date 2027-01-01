package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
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
// That the root was created is no such change (blamesBirth).
func (p *Incident) stepsDown(to *rootcause.CauseRecord) bool {
	told := p.Cause
	if told == nil || to == nil || to.Change != nil && !p.blamesBirth(to) {
		return false
	}
	if to.Root != told.Root {
		return slices.Contains(told.Chain, to.Root) &&
			!slices.Contains(to.Chain, told.Root)
	}
	return to.Rule != told.Rule && to.Score < told.Score
}

// onlyRepeatsScheduler reports a new cause that is only the scheduler's
// reason ("Insufficient cpu") for a failure whose announced incident names
// the object behind it: a preemptor, a node that left. The reason was
// true all along; the evidence of the object ages out before the pods
// are placed, which refutes nothing.
func (m *Manager) onlyRepeatsScheduler(
	previous string, where placement,
) bool {
	p := m.incidents[previous]
	return p != nil && wasAnnounced(p) && p.Cause != nil &&
		p.Cause.Root.Kind != explain.KindScheduling &&
		where.root.Kind == explain.KindScheduling
}

// toldRootFails reports that the root of the cause told is failing now,
// or was less than toldRootHold ago: one of the failures of p is its
// own, or its workload's, and no symptom of another object.
//
// It is asked once per failure placed, and a node outage has thousands of
// them, so the answer over all members is worked out once per Apply; a
// failure placed since (joined) can only turn it true.
func (m *Manager) toldRootFails(p *Incident, joined inventory.EntityID) bool {
	if p.Cause == nil || m.model == nil {
		return false
	}
	seen, ok := m.toldFails[p.ID]
	if !ok || seen.root != p.Cause.Root {
		seen = toldFail{root: p.Cause.Root}
		for member, s := range p.Members {
			if !s.Symptom && !s.Advisory &&
				m.failsAs(member.Entity, seen.root) {
				seen.fails = true
				break
			}
		}
	} else if !seen.fails && m.failsAs(joined, seen.root) {
		seen.fails = p.hasFailureOf(joined)
	}
	if m.toldFails == nil {
		m.toldFails = map[string]toldFail{}
	}
	m.toldFails[p.ID] = seen
	return seen.fails
}

// toldFail is an answer of toldRootFails: for which root it was given.
type toldFail struct {
	root  inventory.EntityID
	fails bool
}

// failsAs reports a failing object that is root, or part of it.
func (m *Manager) failsAs(id, root inventory.EntityID) bool {
	return id == root || defaultRoot(m.model, id) == root
}

// hasFailureOf reports a member that is id's own failure.
func (p *Incident) hasFailureOf(id inventory.EntityID) bool {
	for member, s := range p.Members {
		if member.Entity == id && !s.Symptom && !s.Advisory {
			return true
		}
	}
	return false
}

// keepToldCause drops the cause of where when it steps down from the
// cause p told while the told root still fails (or did lately): the
// cause then stays, and only evidence changes it. It also remembers
// when the told root last failed, and that joined, placed in p with a
// cause, has not lapsed away from it (lapsedAway). A cause that a
// reopen carried over is judged first (judgeCarried).
func (m *Manager) keepToldCause(
	now time.Time, p *Incident, joined inventory.EntityID, where placement,
) placement {
	if where.cause != nil {
		delete(p.causes.lapsed, joined)
	}
	p.judgeCarried(now, where)
	fails := m.toldRootFails(p, joined)
	if fails {
		p.toldRootSeen = now
	}
	where.toldGone = p.Cause != nil && !fails && !p.toldRootSeen.IsZero()
	if where.cause == nil || !p.stepsDown(where.cause) {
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
