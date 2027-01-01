package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// Flip-back damping. A crash loop looks different at each look: the
// container runs, ends with Error, then waits in CrashLoopBackOff, and
// the reasoning may blame the workload, then something it depends on,
// then the workload again, each time for the very same failures. Each
// swing closes one incident as superseded and, with the next, opens a
// new one, with a new first message and a new page, for a failure
// people were told about long ago.

// retakeSuperseded sends a failure that came back to the root of a
// superseded incident to the incident that took over from it. The
// failure is the same story when its object is part of the old
// incident's workload, and the story continues while the new incident
// is open and the old one ended less than RepageWindow ago. A failure
// after RepageWindow is news and gets an incident of its own.
func (m *Manager) retakeSuperseded(
	now time.Time, s detection.Finding, where placement,
) placement {
	old := m.lookup(where.root)
	if old == nil || old.State != Resolved || old.SupersededBy == "" ||
		now.Sub(old.Resolved) > RepageWindow ||
		!m.ofStoryAt(old, s, where.root) {
		return where
	}
	return m.stayUnlessLapsed(now, m.incidents[old.SupersededBy],
		s.Entity, where)
}

// retakeFormer does the same when the incident was not superseded but
// moved: its root changed with the revised cause, and the failure now
// goes back to the root it left. It stays under the root it moved to,
// while that incident is open and the move was less than RepageWindow
// ago.
func (m *Manager) retakeFormer(
	now time.Time, s detection.Finding, where placement,
) placement {
	id, ok := m.former[where.root.String()]
	if !ok {
		return where
	}
	moved := m.incidents[id]
	if moved == nil || moved.formerRoot != where.root ||
		now.Sub(moved.rerootedAt) > RepageWindow {
		delete(m.former, where.root.String())
		return where
	}
	if held := m.lookup(where.root); (held != nil &&
		held.State != Resolved) || !m.ofStoryAt(moved, s, where.root) {
		return where
	}
	if moved.Cause == nil && wasAnnounced(moved) && where.cause != nil &&
		where.cause.Rule != selfRow {
		// The incident lost its cause when it moved, and the failure
		// brings it back: the incident goes back with it.
		delete(m.former, where.root.String())
		m.reroot(now, moved, where.root)
		return where
	}
	return m.stayUnlessLapsed(now, moved, s.Entity, where)
}

// stayWith places the failure in target, if it is announced, keeping
// the cause target has: the reasoning that just flipped back would only
// overwrite it with a lapse.
func (m *Manager) stayWith(
	target *Incident, where placement,
) placement {
	if target == nil || !wasAnnounced(target) {
		return where
	}
	where.root, where.cause, where.unclear = target.Root, nil, false
	return where
}

// stayUnlessLapsed is stayWith for a failure of id that flipped back,
// unless it has pointed away from target for outliveAfter: a flip is
// brief, and a failure that keeps pointing elsewhere follows its
// evidence, whether or not target's root still fails.
func (m *Manager) stayUnlessLapsed(
	now time.Time, target *Incident, id inventory.EntityID,
	where placement,
) placement {
	if target != nil && target.lapsedAway(now, id) {
		return where
	}
	return m.stayWith(target, where)
}

// lapsedAway reports a failure of id that has pointed away from p for
// outliveAfter: every look since the first lapse placed it elsewhere.
// A look that places it in p with a cause starts the count over
// (keepToldCause), so a failure that flips back and forth stays. So
// does a failure that p no longer holds: one that recovered and fails
// again flips afresh (forgetLapse).
func (p *Incident) lapsedAway(now time.Time, id inventory.EntityID) bool {
	if !p.holdsFailureOf(id) {
		p.forgetLapse(id)
	}
	since, ok := p.causes.lapsed[id]
	if !ok {
		if p.causes.lapsed == nil {
			p.causes.lapsed = map[inventory.EntityID]time.Time{}
		}
		p.causes.lapsed[id] = now
		return false
	}
	return now.Sub(since) >= outliveAfter
}

// holdsFailureOf reports a member of p that is a failure of id.
func (p *Incident) holdsFailureOf(id inventory.EntityID) bool {
	for key, s := range p.Members {
		if key.Entity == id && !s.Advisory {
			return true
		}
	}
	return false
}

// forgetLapse drops the lapse count of id once p holds no failure of it.
func (p *Incident) forgetLapse(id inventory.EntityID) {
	if !p.holdsFailureOf(id) {
		delete(p.causes.lapsed, id)
	}
}

// dropMember removes the member of key from p, and the lapse count of
// its object with its last failure there.
func (p *Incident) dropMember(key detection.Key) {
	delete(p.Members, key)
	p.forgetLapse(key.Entity)
}

// FormerRoot is the root the incident was moved away from by its latest
// cause revision; zero when it was never moved. A writer that tells the
// revision says what became of it: a node that recovered, say.
func (p Incident) FormerRoot() inventory.EntityID { return p.formerRoot }

// leaveRoot remembers that p is moving away from its root, and drops
// the memories of moves too old to matter.
func (m *Manager) leaveRoot(now time.Time, p *Incident) {
	m.pruneFormer(now)
	p.formerRoot, p.rerootedAt = p.Root, now
	m.former[p.Root.String()] = p.ID
	m.notePastRoot(p, p.Root)
}

// pruneFormer drops the memories of moves too old to matter, or whose
// incident is gone. Tick calls it too, so the map cannot outlive
// RepageWindow when no incident moves again.
func (m *Manager) pruneFormer(now time.Time) {
	for root, id := range m.former {
		if moved := m.incidents[id]; moved == nil ||
			now.Sub(moved.rerootedAt) > RepageWindow {
			delete(m.former, root)
		}
	}
	m.prunePastRoots()
}

// restoreFormer rebuilds the memory of the move of a restored incident.
// A root left by two incidents remembers the later move.
func (m *Manager) restoreFormer(p *Incident) {
	m.restorePastRoots(p)
	if p.formerRoot == (inventory.EntityID{}) {
		return
	}
	key := p.formerRoot.String()
	if old := m.incidents[m.former[key]]; old != nil &&
		old.rerootedAt.After(p.rerootedAt) {
		return
	}
	m.former[key] = p.ID
}

// ofStoryAt is ofStory for a failure placed at root: it is also the story
// when root is a node of the zone or pool p now speaks for, as when the
// incident of that node was moved to the place.
func (m *Manager) ofStoryAt(
	p *Incident, s detection.Finding, root inventory.EntityID,
) bool {
	return m.ofStory(p, s) || m.placeOf(root, p.Root)
}

// ofStory reports whether the object of s is part of the story p
// tells: p's root is its workload, or the Service in front of it, or the
// zone or pool the node of s is in. The timeline cannot say, as it keeps
// only the latest events.
func (m *Manager) ofStory(p *Incident, s detection.Finding) bool {
	return m.model != nil && (sameChain(m.model, p.Root, s.Entity) ||
		m.placeOf(s.Entity, p.Root))
}

// dropStaleSupersede cancels the supersede of p when the incident that
// took over has ended itself since. Closing p into an incident that is
// already resolved would say "moved there" about a story nobody tells.
// p goes on as it is: its members come back, or it recovers on its own.
func (m *Manager) dropStaleSupersede(p *Incident, now time.Time) {
	if p.SupersededBy == "" {
		return
	}
	if target := m.incidents[p.SupersededBy]; target == nil ||
		target.State == Resolved {
		p.unsupersede(now, whyUnsupersedeEnded)
	}
}
