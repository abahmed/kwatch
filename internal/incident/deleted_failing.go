package incident

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Deleted while failing. A failure also ends when its object is
// deleted: a failed Job removed by its owner or a deploy hook, a
// crashing Deployment deleted with its pods. Its finding goes away
// as a recovery's would, but nothing recovered. When the last failing
// member of an incident leaves that way, the incident remembers the
// deleted object, and its resolve says the object was deleted rather
// than healthy. A pod deleted under a workload that still exists is
// replaced, not removed, a failure that was the deletion itself being
// stuck recovered when it finished, and a node has its own removal
// wording.

// noteLeaving records how failing member s left p now: a recovery here,
// unless its object still fails, when it ended, and the deletion that
// took it.
func (m *Manager) noteLeaving(
	now time.Time, p *Incident, s detection.Finding, stillFailing bool,
) {
	if !s.Advisory && !stillFailing {
		p.recoveredHere, p.Moved.recovered = true, true
	}
	p.noteEnded(now, s, !stillFailing)
	// Reworded or recovered, it did not move: the tier it gave holds.
	p.left.recovered = p.left.recovered || !s.Advisory
	m.noteGoneFailing(p, s, stillFailing)
}

// noteGoneFailing notes, when s was the last failing member of p, the
// object whose deletion took it: zero after a recovery, or while s's
// object still fails in another way.
func (m *Manager) noteGoneFailing(
	p *Incident, s detection.Finding, stillFailing bool,
) {
	if s.Advisory || hasFailingMember(p) {
		return
	}
	p.Pending.goneFailing = inventory.EntityID{}
	if !stillFailing && m.model != nil && !deletionStuck(s) {
		p.Pending.goneFailing = m.deletedObject(p, s.Entity)
	}
}

// deletionStuck reports a failure that is the object's own deletion
// not finishing (a namespace or pod stuck terminating): the deletion
// that ends it is its recovery.
func deletionStuck(s detection.Finding) bool {
	return s.Mode == detection.ModeStuckDeleting ||
		s.Mode == detection.ModeTerminating
}

// deletedObject is the object whose deletion took member id of p: the
// workload it belongs to (Belongs, read before the deletion), else id
// itself, when both are gone and the deletion was seen since p opened.
// Zero when id still exists, its workload lives on to replace it, or
// it is a node.
func (m *Manager) deletedObject(
	p *Incident, id inventory.EntityID,
) inventory.EntityID {
	object := id
	if w, ok := p.Belongs[id]; ok && w.Name != "" {
		object = w
	}
	if id.Kind == kube.KindNode || object.Kind == kube.KindNode ||
		m.model.Exists(id) || !removedSince(m.model, object, p.Opened) {
		return inventory.EntityID{}
	}
	return object
}

// deletedReason moves the deletion noted at the end of p's failure to
// DeletedFailing and words the resolve for it: a recovery reason
// ("healthy for 3m0s", "stable for 15m0s") becomes
// ReasonDeletedWhileFailing. Any other reason (kwatch stopped
// tracking, could not confirm) is kept, and so is the wording. An
// object that exists again (a Job deleted and recreated under its name
// by a deploy hook) is checked at resolve time: its recreation
// recovered, and the reason is kept.
func deletedReason(
	model inventory.Reader, p *Incident, why Reason,
) Reason {
	p.DeletedFailing = inventory.EntityID{}
	gone := p.Pending.goneFailing
	p.Pending.goneFailing = inventory.EntityID{}
	if gone.Name == "" || !recoveryReason(why) ||
		(model != nil && model.Exists(gone)) {
		return why
	}
	p.DeletedFailing = gone
	return ReasonDeletedWhileFailing
}

// recoveryReason reports a resolve reason that says the incident got
// well: healthy, or stable, for its hold.
func recoveryReason(why Reason) bool {
	return strings.HasPrefix(string(why), "healthy for ") ||
		strings.HasPrefix(string(why), "stable for ")
}
