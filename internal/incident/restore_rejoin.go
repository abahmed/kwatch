package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// A restored incident has no members until its failures are found again,
// and the model they are placed with is rebuilt from a fresh list: the
// evidence that tied a failure to the incident's root, such as a change
// or a deletion older than the list, may be gone. Placed on that partial
// view alone, a failure of an object the incident was saved with would
// open an incident of its own and split what people were told as one
// problem.
//
// So such a failure goes back to its saved incident first, before any
// regrouping: the incident keeps its root, its members and its cause.
// Only new evidence moves it (newEvidence, splitsOff). A configuration
// risk (Advisory) is never put back; it joins the incident of its own
// object as usual.

// rejoin is what a restored live incident brings back for heldBy.
type rejoin struct {
	// of maps an object the incident was saved with to its ID. An
	// object saved with two incidents goes back to the first restored.
	of map[inventory.EntityID]string
	// savedAt is, per incident, the time of its last saved event: a
	// change to its root or cause after it is news of this run.
	savedAt map[string]time.Time
	// advisories are, per incident, the risks it was saved with
	// (restore_advisory.go).
	advisories map[string][]detection.Key
}

// indexRejoin remembers the saved objects of restored live incident p.
func (m *Manager) indexRejoin(p *Incident) {
	if p.State == Resolved || p.SupersededBy != "" {
		return
	}
	if m.rejoin.of == nil {
		m.rejoin.of = map[inventory.EntityID]string{}
		m.rejoin.savedAt = map[string]time.Time{}
	}
	m.rejoin.savedAt[p.ID] = lastSaved(p)
	for _, entity := range p.formerMembers {
		if _, taken := m.rejoin.of[entity]; !taken {
			m.rejoin.of[entity] = p.ID
		}
	}
}

// lastSaved is the newest time a restored record shows.
func lastSaved(p *Incident) time.Time {
	at := p.Opened
	for _, e := range p.Timeline {
		if e.At.After(at) {
			at = e.At
		}
	}
	return at
}

// heldBy is the incident that holds s: the one it is a member of or,
// for a failure not placed since the restart, the restored incident its
// object was saved with, unless its placement is new evidence. That one
// takes it back (byMember), and attach keeps it there (keepsMember,
// keepsRejoined).
func (m *Manager) heldBy(
	now time.Time, s detection.Finding, where placement,
) (string, bool) {
	key := s.Key()
	if id, placed := m.byMember[key]; placed {
		return id, true
	}
	if s.Advisory || m.newEvidence(s, where) {
		return "", false
	}
	p := m.savedHolder(s.Entity)
	if p == nil || !m.splitsOff(now, p, where) {
		return "", false
	}
	logMember("rejoins", p, key)
	m.byMember[key] = p.ID
	return p.ID, true
}

// keepsRejoined keeps a failure of a workload a restored incident was
// saved with in that incident while its placement is no new evidence
// (heldBy): what the rebuilt model no longer shows does not
// split the incident. A placement that rules the incident's root or
// cause out (ruledOutFor) is a revision, as in a run without a restart.
func (m *Manager) keepsRejoined(
	now time.Time, previous string, s detection.Finding, where placement,
) bool {
	p := m.incidents[previous]
	return p != nil && p.restored && !s.Advisory &&
		!m.newEvidence(s, where) && !ruledOutFor(p, where) &&
		m.savedWith(p, s.Entity) && m.splitsOff(now, p, where)
}

// savedWith reports an object of a workload restored incident p was
// saved with, such as a pod of a saved Deployment.
func (m *Manager) savedWith(p *Incident, entity inventory.EntityID) bool {
	for _, saved := range p.formerMembers {
		if saved == entity || sameChain(m.model, saved, entity) {
			return true
		}
	}
	return false
}

// splitsOff reports a placement that would take a failure out of
// restored incident p, which people were told about, to another
// workload that has no live incident, while p's root is unchanged since
// it was saved and still fails as it did. An incident of that workload
// that resolved is history, such as one closed into p: it does not
// take the failure. A move inside p's own workload, such as to its
// ReplicaSet, one away from a root the model does not know, or one
// after its root or cause changed or recovered, is left to attach.
func (m *Manager) splitsOff(
	now time.Time, p *Incident, where placement,
) bool {
	return wasAnnounced(p) && p.Root != where.root &&
		!m.liveAt(where.root) &&
		!sameChain(m.model, where.root, p.Root) &&
		m.knownRoot(p.Root) && !m.changedSinceSaved(p) &&
		m.rootStillFails(now, p)
}

// ruledOutFor reports a placement whose area ruled out p's root or
// cause root: a check spoke against it, such as the edit it blames
// being undone while the failure goes on. That is evidence the rebuilt
// model holds, not evidence it lacks, and the run before would have
// moved the failure at its next look just the same.
func ruledOutFor(p *Incident, where placement) bool {
	for _, root := range where.ruledOut {
		if root == p.Root || p.Cause != nil && root == p.Cause.Root {
			return true
		}
	}
	return false
}

// liveAt reports a live incident of root.
func (m *Manager) liveAt(root inventory.EntityID) bool {
	p := m.lookup(root)
	return p != nil && p.State != Resolved
}

// rootStillFails reports a restored incident whose root still fails as
// it did when it was saved: by a failure of its own, or, for a root saved
// without one, by a failure of its workload (the crash of a pod of a
// Deployment). A root that never failed by itself (a deleted binding, a
// missing secret) shows no recovery, so it holds as long as the incident.
// During the restore grace the root's failure may not be back yet. Once
// the root recovered, nothing ties the failures saved with it to it.
func (m *Manager) rootStillFails(now time.Time, p *Incident) bool {
	if m.inGrace(p, now) ||
		(len(p.rootReasons) == 0 && !m.savedFailingRoot(p)) {
		return true
	}
	for _, f := range p.Members {
		if !f.Advisory && m.failsAsRoot(p, f) {
			return true
		}
	}
	return false
}

// savedFailingRoot reports a root saved without a failure of its own
// whose workload failed among the members p was saved with.
func (m *Manager) savedFailingRoot(p *Incident) bool {
	for _, saved := range p.formerMembers {
		if saved == p.Root || sameChain(m.model, saved, p.Root) {
			return true
		}
	}
	return false
}

// failsAsRoot reports a member whose failure is the failure of p's root:
// one of the root's own, or, for a root saved without one, any failure
// of the root or of its workload, a symptom too.
func (m *Manager) failsAsRoot(p *Incident, s detection.Finding) bool {
	if len(p.rootReasons) > 0 {
		return s.Entity == p.Root && !s.Symptom
	}
	return s.Entity == p.Root || sameChain(m.model, s.Entity, p.Root)
}

// changedSinceSaved reports a change to p's root or cause root after
// the last event p was saved with, or after the restored clocks were
// saved if that is later: the run before saw a change made until then
// and kept p as it was, so it is no news of this run.
func (m *Manager) changedSinceSaved(p *Incident) bool {
	since, ok := m.rejoin.savedAt[p.ID]
	if !ok {
		return true
	}
	if m.startsSaved.After(since) {
		since = m.startsSaved
	}
	roots := []inventory.EntityID{p.Root}
	if p.Cause != nil && p.Cause.Root != p.Root {
		roots = append(roots, p.Cause.Root)
	}
	for _, root := range roots {
		for _, change := range m.model.Changes(root, since) {
			if change.At.After(since) {
				return true
			}
		}
	}
	return false
}

// savedHolder is the restored incident still live that entity was saved
// with, or nil.
func (m *Manager) savedHolder(entity inventory.EntityID) *Incident {
	p := m.incidents[m.rejoin.of[entity]]
	if p == nil || p.State == Resolved || p.SupersededBy != "" {
		return nil
	}
	return p
}

// knownRoot reports a root the rebuilt model holds or knows was
// deleted. A root it never saw, such as a missing Service a rule
// inferred from a pod or a failure signature, is only as good as the
// evidence that names it again: without it the incident is handed over
// to the one that holds its failures (handover.go).
func (m *Manager) knownRoot(root inventory.EntityID) bool {
	if m.model == nil {
		return false
	}
	if m.model.Exists(root) {
		return true
	}
	for _, change := range m.model.Changes(root, time.Time{}) {
		if change.Deleted {
			return true
		}
	}
	return false
}

// newEvidence reports a placement that says more than that s fails on
// its own: it names a cause other than the failing workload itself, or
// a root outside the workload of s.
func (m *Manager) newEvidence(s detection.Finding, where placement) bool {
	if where.cause != nil && where.cause.Rule != selfRow {
		return true
	}
	return m.model == nil || !sameChain(m.model, where.root, s.Entity)
}
