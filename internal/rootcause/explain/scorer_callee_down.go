package explain

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

const (
	// CalleeDownWeight is what a release loses as the cause of its own
	// crashes when the Service its pods name had nothing to answer with.
	CalleeDownWeight = -0.45
	// CalleeDownLead is how long before the release the Service may have
	// broken. A release that fails on a Service that was down for longer,
	// while the old one kept working, may be what began to call it.
	CalleeDownLead = 5 * time.Minute
)

// scoreCalleeDown counts against a workload's own release when every
// failing pod names a Service that has no ready endpoint, because of
// what happened to the workload behind it: the call fails whatever the
// release holds, and undoing the release would mend nothing. A release
// that edited the call itself is left alone.
func scoreCalleeDown(v *view, c *candidate) outcome {
	changes := v.changesOf(c.id)
	if len(changes) == 0 || len(c.others()) == 0 ||
		!ownReleaseRows[c.bestMatch().match.row.Name] {
		return outcome{}
	}
	var callee inventory.EntityID
	for _, effect := range c.others() {
		if c.covers[effect].derived {
			continue
		}
		call, ok := v.clusterCallOf(effect)
		if !ok || !v.noReadyEndpoints(call.service) ||
			!v.brokeOnItsOwn(call.service, c.id, changes[0].At) ||
			editsCall(changes, call.service) {
			return outcome{}
		}
		callee = call.service
	}
	if callee.Name == "" {
		return outcome{}
	}
	return outcome{weight: CalleeDownWeight,
		text: "Service " + callee.Name + ", which its pods call, has " +
			"no ready endpoint whatever the release holds"}
}

// ownReleaseRows blame a workload's own release for its own failures.
var ownReleaseRows = map[string]bool{
	RuleOwnChange: true, RuleRollout: true,
}

// brokeOnItsOwn reports a workload behind the Service, other than
// caller, that changed or began to fail no earlier than CalleeDownLead
// before release.
func (v *view) brokeOnItsOwn(
	service, caller inventory.EntityID, release time.Time,
) bool {
	from := release.Add(-CalleeDownLead)
	for _, owner := range v.backendOwners(service) {
		if owner == caller {
			continue
		}
		start := v.startOf(owner)
		for _, change := range v.changesOf(owner) {
			start = start.earlier(change.At)
		}
		if start.ok && !start.t.Before(from) {
			return true
		}
	}
	return false
}

// editsCall reports a change that sets a value naming the Service.
func editsCall(
	changes []inventory.Change, service inventory.EntityID,
) bool {
	for _, change := range changes {
		for _, field := range change.Fields {
			if strings.Contains(field.After, service.Name) {
				return true
			}
		}
	}
	return false
}

func init() {
	scorers = append(scorers, scorer{"callee-down", scoreCalleeDown})
}
