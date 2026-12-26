package compose

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// firstRolloutLead says plainly that a workload has never worked: "api
// in shop has never become healthy since it was created 12 minutes
// ago." It applies only when the workload's own finding says its first
// rollout is still unhealthy, and nothing else is blamed: a named cause
// is the better lead.
func firstRolloutLead(f caseFacts) (string, bool) {
	root := f.p.Root
	if !f.ok || !incident.IsWorkload(root.Kind) || root != leadSubject(f) ||
		blamesAnother(f) || revealsOwnCause(f) {
		return "", false
	}
	created, ok := neverHealthySince(f, root)
	if !ok || f.worked[root] {
		return "", false
	}
	return f.leadName(root) + " has never become healthy since " +
		"it was created " + humanDuration(f.now.Sub(created)) + " ago", true
}

// neverHealthySince is when the workload was created, from the member
// finding of the workload that says its first rollout never worked.
func neverHealthySince(
	f caseFacts, workload inventory.EntityID,
) (time.Time, bool) {
	for _, m := range f.members {
		if m.Entity != workload {
			continue
		}
		created, err := time.Parse(time.RFC3339,
			evidence(m, detection.EvidenceNeverHealthy))
		if err == nil {
			return created, true
		}
	}
	return time.Time{}, false
}

// blamesAnother reports a cause that is neither the incident's root
// nor "it fails on its own".
func blamesAnother(f caseFacts) bool {
	cause := f.p.Cause
	return cause != nil && !selfCause(cause) && cause.Root != f.p.Root
}

// revealsOwnCause reports the message that tells a thread, for the first
// time, which setting of the workload itself is wrong: that it never
// worked was said already, and is not what is now known.
func revealsOwnCause(f caseFacts) bool {
	return f.reason == incident.ReasonCauseRevised && ownCause(f.p.Cause)
}

// createdFailureWindow is how soon after its creation a workload must
// have started failing for the message to say it never worked. Later it
// may have run fine first, and nothing kwatch keeps tells the two apart.
const createdFailureWindow = time.Minute

// createdLead says that a workload which failed from the start never
// worked: it was created shortly before it failed, and nothing is read
// into "its dependents failed after it changed". Its creation is a fact
// about it, never its cause: the cause, if any, is said apart. It
// covers Deployments, StatefulSets and DaemonSets, whether their pods
// are unready or crash.
func createdLead(f caseFacts) (string, bool) {
	change := blamedChange(f)
	if (change == nil || !ownCreation(f, *change)) && startFails(f) {
		change = creationOf(f)
	} else if change != nil && !ownCreation(f, *change) {
		change = nil
	}
	if change == nil || blamesAnother(f) || revealsOwnCause(f) {
		return "", false
	}
	onset := f.p.Onset()
	if !onset.IsZero() && onset.Sub(change.At) > createdFailureWindow {
		return "", false
	}
	workload := affectedWorkload(f)
	if f.worked[workload] {
		return "", false
	}
	return f.leadName(workload) + " has never worked since it was " +
		"created at " + clock(change.At), true
}

// startModes are lead modes of a workload whose pods start and fail,
// or cannot start: a new one with them has never worked. A pod that
// waits (Pending, gated) keeps the lead that says what it waits for.
var startModes = []detection.Mode{detection.ModeCrashLoop,
	detection.ModeError, detection.ModeRestarting, detection.ModeExit,
	detection.ModeCreateError, detection.ModeImagePull}

// startFails reports a lead in one of startModes.
func startFails(f caseFacts) bool {
	if !f.ok {
		return false
	}
	mode := findingMode(f.lead)
	for _, m := range startModes {
		if mode.Within(m) {
			return true
		}
	}
	return false
}

// creationOf is the creation of the workload the message is about
// among the recent changes, or nil.
func creationOf(f caseFacts) *inventory.Change {
	for i := range f.changes {
		if ownCreation(f, f.changes[i]) {
			return &f.changes[i]
		}
	}
	return nil
}

// ownCreation reports that change is the creation of the workload the
// message is about.
func ownCreation(f caseFacts, change inventory.Change) bool {
	workload := affectedWorkload(f)
	return change.Created && change.Entity == workload &&
		incident.IsWorkload(workload.Kind)
}

// createdBlame reports a cause whose blamed change is the creation of
// the failing workload itself. A new policy or config that broke
// others still failed them after it changed.
func createdBlame(cause *rootcause.CauseRecord) bool {
	return cause.Change != nil && cause.Change.Created &&
		incident.IsWorkload(cause.Change.Entity.Kind)
}
