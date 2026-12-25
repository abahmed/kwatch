package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// unreadOutageWindow is how long before a crash a Service may have lost
// its last backend and still be what the crash is about.
const unreadOutageWindow = 30 * time.Minute

// ownBlameRows blame a workload for its own crash: nothing else explains
// it, or it changed.
var ownBlameRows = map[string]bool{selfRow.Name: true,
	RuleOwnChange: true, RuleRollout: true}

// blindToUnreadCall reports a workload blamed for its own crash of which
// kwatch has no word the program printed, while a Service beside it had
// just lost its last backend: the crash may be a failed call to it, and
// only the words would tell. What the release itself proves still counts.
func (v *view) blindToUnreadCall(c *candidate, got []Contribution) bool {
	if provedByRelease(got) {
		return false
	}
	doubted := false
	for _, effect := range c.direct() {
		how := c.covers[effect]
		if how.derived || effect == c.id {
			continue
		}
		pod, ok := v.unitOf(effect)
		if !ok || !ownBlameRows[how.match.row.Name] ||
			!v.crashedWordless(pod) || !v.outageBeside(pod) {
			return false
		}
		doubted = true
	}
	return doubted
}

// crashedWordless reports a pod that failed the way a failed call makes a
// program fail, with no line of its own read.
func (v *view) crashedWordless(pod inventory.EntityID) bool {
	if len(v.unitFindings(pod)) == 0 {
		return false
	}
	for _, id := range v.failureUnit(pod) {
		if v.previousLogLine(id) != "" {
			return false
		}
		for _, f := range v.s.Findings[id] {
			for _, e := range f.Evidence {
				if e.Label == detection.EvidenceError && e.Value != "" {
					return false
				}
			}
		}
	}
	return true
}

// outageBeside reports a Service in the namespace of pod, of another
// workload, that lost its last backend shortly before pod failed.
func (v *view) outageBeside(pod inventory.EntityID) bool {
	onset := v.earliestSince(v.failureUnit(pod))
	if !onset.ok {
		return false
	}
	for _, service := range v.s.Model.EntitiesIn(
		kube.KindService, pod.Namespace) {
		since, known := v.emptySince(service)
		if !known || v.selected(service)[pod] || !v.noReadyEndpoints(service) {
			continue
		}
		if v.observedAtStart(since) || !since.After(onset.t) &&
			onset.t.Sub(since) <= unreadOutageWindow {
			return true
		}
	}
	return false
}

// emptySince is when the newest slice of a Service last had its ready
// endpoints change.
func (v *view) emptySince(service inventory.EntityID) (time.Time, bool) {
	var last time.Time
	for _, slice := range rootcause.Reach(v.s.Model, service,
		inventory.Incoming, 1, inventory.Backs) {
		entity, ok := v.s.Model.Entity(slice.ID)
		if !ok {
			continue
		}
		ready, ok := entity.Attribute(kube.AttrEndpointsReady)
		if ok && ready.Since.After(last) {
			last = ready.Since
		}
	}
	return last, !last.IsZero()
}
