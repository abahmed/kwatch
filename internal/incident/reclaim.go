package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// A told incident whose failures another incident took over is closed
// into it ("Moved"). The failure goes on there. When it later leaves
// that incident while still failing, as when the other incident's
// cause no longer explains it, it is back at its own root. It is no
// new problem: people were told about it in its own thread. So its old
// incident opens again under the same ID and thread, and says it is
// still failing and no longer part of the other incident. A failure
// that recovered in between is a return like any other (reopen, recur).

// MovedReopenWindow is how long after a told incident was closed into
// another its failure, still failing, may come back to its own thread.
// The "Moved" resolve keeps the thread that long. It matches how long a
// resolved incident is kept by default (DefaultRemember).
const MovedReopenWindow = DefaultRemember

// maxClosedInto bounds the chain of incidents followed from a closed
// one: it was closed into one that may itself have been closed into
// another.
const maxClosedInto = 4

// reclaims reopens p, the resolved incident of the root of s, when p
// was closed into another incident that s has just left while still
// failing (leftInto). It reports whether it did.
func (m *Manager) reclaims(
	now time.Time, p *Incident, s detection.Finding,
) bool {
	if p.State != Resolved || p.quiet || p.ThreadKept() == 0 ||
		p.SupersededBy == "" || now.Sub(p.Resolved) > MovedReopenWindow {
		return false
	}
	from, ok := m.leftInto(now, p, s)
	if !ok {
		return false
	}
	m.reclaim(p, now, from)
	return true
}

// ThreadKept is how long the resolve of p keeps its thread for a
// failure that may continue it: ReopenWindow for one that may reopen
// (CanReopen), MovedReopenWindow for a told incident closed into
// another, and zero for any other.
func (p Incident) ThreadKept() time.Duration {
	told := p.sent.told &&
		(p.Tier >= Notify || p.Tier == Digest || p.Delivery.PageHeld())
	switch {
	case !told:
		return 0
	case p.SupersededBy != "":
		return MovedReopenWindow
	}
	return ReopenWindow
}

// leftInto is the root of the incident, among those p was closed into,
// that s kept failing in until now: s left it in this very placement,
// or, after a restart, it was saved failing there and is back during
// the restore grace. Either way no recovery came in between.
func (m *Manager) leftInto(
	now time.Time, p *Incident, s detection.Finding,
) (inventory.EntityID, bool) {
	left, moved := m.flips[s.Key()]
	id := p.SupersededBy
	for range maxClosedInto {
		q := m.incidents[id]
		if q == nil || q == p {
			break
		}
		if moved && left.at.Equal(now) && left.from == q.Root {
			return q.Root, true
		}
		if q.State != Resolved && m.inGrace(q, now) &&
			m.savedWith(q, s.Entity) && m.heldRoot(p.Root, s) {
			return q.Root, true
		}
		id = q.SupersededBy
	}
	return inventory.EntityID{}, false
}

// heldRoot reports a root that s may go back to during the restore
// grace: the failure's own workload, or an object the rebuilt model
// holds. The half-rebuilt model may for a moment place a failure at a
// root it only infers, such as a gone Service a leftover webhook still
// calls. That is no evidence the failure left the incident it was
// saved in: reclaiming on it would reopen the closed incident, move
// the restored one there and back again, and tell both moves.
func (m *Manager) heldRoot(
	root inventory.EntityID, s detection.Finding,
) bool {
	if m.model == nil {
		return false
	}
	return m.model.Exists(root) || sameChain(m.model, root, s.Entity)
}

// reclaim opens the closed incident p again for its failure, which
// left the incident of from while still failing. Unlike reopen it
// counts no new occurrence and no flap cycle: the failure never
// stopped. Like reopen, a page notifies instead of paging again, and
// one "failing again" update, that says where it was, is owed.
func (m *Manager) reclaim(
	p *Incident, now time.Time, from inventory.EntityID,
) {
	m.dropResolved(p.ID, p.Root.String())
	if isPage(p) {
		p.Delivery.HoldAtNotify()
	}
	p.SupersededBy, p.SupersededRoot = "", inventory.EntityID{}
	p.Moved.Into, p.Moved.IntoReach = "", ReachChat
	p.State, p.Opened, p.Announced = Open, now, now
	p.Resolved, p.RecoveringSince, p.Reminded = time.Time{}, time.Time{},
		time.Time{}
	p.Reminders = 0
	p.Fix, p.FixedBy, p.Recovery = "", nil, Recovery{}
	p.Attempt, p.attemptSeen, p.attemptLate = nil, nil, false
	p.marks.Failures, p.marks.Errors, p.marks.Reached = nil, nil, nil
	if p.Tier != Digest {
		m.setTier(p, Notify, now, "reopened")
	}
	p.Pending.ScheduleLeftUpdate(now, from)
	p.note(now, "still failing; no longer part of "+describe(from))
	logLifecycle(p, "reopen", "incident reopened",
		"from", from.String())
	m.noteReopened(p, now)
	m.changed[p.ID] = true
}
