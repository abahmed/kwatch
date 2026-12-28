package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Reasons of the updates that follow a fix attempt.
const (
	// ReasonFixAttempt is an update because someone changed the root's
	// workload, or a ConfigMap or Secret it uses, while the incident was
	// open: a rollout started, a config was edited. It is recorded and
	// not sent (attemptUpdate).
	ReasonFixAttempt Reason = "fix attempt"
	// ReasonFixStillFailing is the one update that says the incident
	// still fails FixWatch after its fix attempt, in a way it did not
	// before (fix_outcome.go).
	ReasonFixStillFailing Reason = "fix attempt still failing"
)

// attemptKinds are the objects whose edit counts as an attempt to fix a
// failure: the workloads and the configuration their pods read.
var attemptKinds = map[inventory.Kind]bool{
	kube.KindDeployment:  true,
	kube.KindStatefulSet: true,
	kube.KindDaemonSet:   true,
	kube.KindConfigMap:   true,
	kube.KindSecret:      true,
}

// touchesAttemptKind reports whether one of ids could carry a fix
// attempt, so the manager looks at the change history only then.
func touchesAttemptKind(ids []inventory.EntityID) bool {
	for _, id := range ids {
		if attemptKinds[id.Kind] {
			return true
		}
	}
	return false
}

// findAttempt returns the newest fix attempt on p's root workload, or on
// a ConfigMap or Secret it uses, made after the incident was announced
// and after the attempt already reported. Scaling is no attempt: an
// autoscaler reacts to a failure, it does not fix it. Nil when none.
func findAttempt(
	model inventory.HistoryReader, p *Incident, now time.Time,
) *inventory.Change {
	if model == nil || storageRoot(p.Root) {
		return nil
	}
	since := p.Announced
	for _, known := range []*inventory.Change{p.Attempt, p.attemptSeen} {
		if known != nil && known.At.After(since) {
			since = known.At
		}
	}
	return newestAttempt(model.ChangeSets(p.Root, since), since, now)
}

// newestAttempt is the newest attempt among the change sets, or nil.
func newestAttempt(
	sets []inventory.ChangeSet, since, now time.Time,
) *inventory.Change {
	var latest *inventory.Change
	for _, set := range sets {
		for _, change := range set.Changes {
			if !isAttempt(change, since, now) {
				continue
			}
			if latest == nil || change.At.After(latest.At) {
				found := change
				latest = &found
			}
		}
	}
	return latest
}

// storageRoot reports a root that is stored data: a claim or a volume.
// Rolling out the workload that merely uses it does not repair it.
func storageRoot(id inventory.EntityID) bool {
	return id.Kind == kube.KindPVC || id.Kind == kube.KindPV
}

// isAttempt reports a change after since that edits a workload's pod
// template or a configuration object's data.
func isAttempt(change inventory.Change, since, now time.Time) bool {
	if !attemptKinds[change.Entity.Kind] || !change.At.After(since) ||
		change.At.After(now) || change.Deleted || change.Created {
		return false
	}
	switch change.Classify() {
	case inventory.ClassRollout, inventory.ClassImage, inventory.ClassConfig:
		return true
	}
	return false
}

// attemptMessageBudget is how many messages (Incident.Revision counts
// them) an incident may already have sent and still get a fix-attempt
// update: the announcement, a few updates, the resolve. Past it the
// attempt is remembered, so the resolve can credit it, but not announced.
const attemptMessageBudget = 3

// observeAttempts records, for every open incident, a fix attempt that
// arrived with this Apply. It runs when a workload or configuration
// object changed, so the change history is read only then. Recording is
// separate from telling: an earlier step may end the tick, and the
// attempt waits in attemptSeen for a tick when none does.
func (m *Manager) observeAttempts(dirty []inventory.EntityID, now time.Time) {
	if !touchesAttemptKind(dirty) {
		return
	}
	for _, id := range m.liveIDs() {
		p := m.incidents[id]
		if p.State != Open {
			continue
		}
		if change := findAttempt(m.model, p, now); change != nil {
			p.attemptSeen = change
			p.noteFailures(*change)
		}
	}
}

// attemptUpdate records a fix attempt when the change was seen, and
// decides the one update about it when the incident fails in a new way
// FixWatch later; failing as before is noted without a message. A pending
// material change goes first, so the attempt never swallows news; the
// attempt stays recorded until then.
// The one exception is news of the attempt itself (attemptNewsOnly),
// which the "still failing" update carries.
func (m *Manager) attemptUpdate(p *Incident, now time.Time) (Decision, bool) {
	if p.Tier < Notify ||
		fingerprint(p) != p.Digest && !m.lateCarriesNews(p) {
		return Decision{}, false
	}
	if staleRestoredAttempt(p, now) {
		// Restored long after its "still failing" update was due:
		// the watch ends without one, and without news.
		p.attemptLate = true
		p.Digest = fingerprint(p)
		return Decision{}, false
	}
	why := m.noteAttempt(p, now)
	switch {
	case why == "":
		return Decision{}, false
	case why == ReasonFixAttempt:
		// Whoever made the change knows of it. The result is the news:
		// the resolve names it, or one update says what fails now.
		p.Digest = fingerprint(p)
		return Decision{}, false
	}
	fails := p.newFailure()
	if fails == nil || p.Revision > attemptMessageBudget {
		// It fails as it did, or is out of budget: remember it without
		// a message.
		p.note(now, "still failing after the fix attempt")
		p.Digest = fingerprint(p)
		return Decision{}, false
	}
	p.Pending.MarkNewFailure(fails)
	d := m.decide(p, Update, why)
	p.Pending.MarkNewFailure(nil)
	return d, true
}

// AttemptFailed reports that the incident still failed FixWatch after its
// latest fix attempt.
func (p Incident) AttemptFailed() bool {
	return p.Attempt != nil && p.attemptLate
}

// noteAttempt moves a recorded fix attempt to Attempt, or notes that
// the last one still fails FixWatch later, and returns the reason to
// tell people. Empty when there is nothing new.
func (m *Manager) noteAttempt(p *Incident, now time.Time) Reason {
	if p.attemptSeen != nil {
		p.Attempt, p.attemptLate = p.attemptSeen, false
		p.attemptSeen = nil
		return ReasonFixAttempt
	}
	if p.Attempt != nil && !p.attemptLate &&
		!now.Before(p.Attempt.At.Add(FixWatch)) {
		p.attemptLate = true
		return ReasonFixStillFailing
	}
	return ""
}

// restoredAttemptSlack is how long past FixWatch a restored incident
// may still say its fix attempt failed: the restore grace, while its
// findings come back after a restart.
const restoredAttemptSlack = 10 * time.Minute

// staleRestoredAttempt reports a restored incident still watching a
// fix attempt older than FixWatch and restoredAttemptSlack, with no
// newer attempt seen: kwatch was down when its "still failing" update
// was due, and saying it now is old news.
func staleRestoredAttempt(p *Incident, now time.Time) bool {
	return p.restored && p.attemptSeen == nil && p.Attempt != nil &&
		!p.attemptLate &&
		now.After(p.Attempt.At.Add(FixWatch+restoredAttemptSlack))
}

// watchingAttempt reports an incident inside FixWatch after the fix
// attempt it told, waiting to say whether the attempt worked.
func watchingAttempt(p *Incident, now time.Time) bool {
	return p.Attempt != nil && !p.attemptLate &&
		now.Before(p.Attempt.At.Add(FixWatch))
}

// lateCarriesNews reports a "still failing" update due with changes
// that are only the attempt's own (attemptNewsOnly): the update says
// them, so they need no message first.
func (m *Manager) lateCarriesNews(p *Incident) bool {
	return p.attemptSeen == nil && p.Attempt != nil && !p.attemptLate &&
		m.attemptNewsOnly(p)
}

// attemptNewsOnly reports changes since the last message that a fix
// rollout makes on its own while it fails: new pods of the root's
// workload failing as the old ones did, old pods going, the rollout
// stalling, the cause moving inside the workload. They are the attempt
// not working, which the one "still failing" update says at FixWatch.
// A failure outside the workload, or a rise of the tier, is news.
func (m *Manager) attemptNewsOnly(p *Incident) bool {
	if m.model == nil || p.Tier > p.Delivery.SentTier() {
		return false
	}
	for key := range failingKeys(p) {
		if _, told := p.decided[key]; told {
			continue
		}
		if !sameChain(m.model, p.Root, key.Entity) {
			return false
		}
	}
	return p.Cause == nil || p.Cause.Root.Kind == "" ||
		sameChain(m.model, p.Root, p.Cause.Root)
}
