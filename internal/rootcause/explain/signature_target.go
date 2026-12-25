package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Two programs that write the same words about two different Services
// ("request to http://db:8080 failed" in two namespaces) have two
// problems. The words alone would make them one incident.

// applySignatureTargets keeps failure-signature coverage only for the
// failures that call one same Service, when their errors name existing
// Services: the one that most workloads call. Failures whose error names
// no Service stay.
func (v *view) applySignatureTargets(cs *candidateSet) {
	for _, id := range sortedKeys(cs.byID) {
		c := cs.byID[id]
		if id.Kind != KindFailureSignature {
			continue
		}
		callers := map[inventory.EntityID][]inventory.EntityID{}
		for _, effect := range c.direct() {
			if service, ok := v.serviceQuoted(effect); ok {
				callers[service] = append(callers[service], effect)
			}
		}
		if len(callers) < 2 {
			continue
		}
		v.keepMostCalled(cs, c, callers)
		if len(c.direct()) == 0 {
			delete(cs.byID, id)
		}
	}
}

// keepMostCalled drops from c the failures that call another Service than
// the one most workloads call.
func (v *view) keepMostCalled(
	cs *candidateSet, c *candidate,
	callers map[inventory.EntityID][]inventory.EntityID,
) {
	kept := v.mostCalled(callers)
	for _, service := range sortedKeys(callers) {
		if service == kept {
			continue
		}
		for _, effect := range callers[service] {
			c.dropCover(effect)
			cs.rejectInsufficient(c.id, effect, "the failures sharing "+
				"this error call different services")
		}
	}
}

// mostCalled is the service with callers in the most workloads, the
// first by name when several tie.
func (v *view) mostCalled(
	callers map[inventory.EntityID][]inventory.EntityID,
) inventory.EntityID {
	var best inventory.EntityID
	most := 0
	for _, service := range sortedKeys(callers) {
		if n := v.workloadsOf(callers[service]); n > most {
			best, most = service, n
		}
	}
	return best
}

// serviceQuoted is the existing Service the error of a failing pod
// names, whatever it says went wrong with the call.
func (v *view) serviceQuoted(
	effect inventory.EntityID,
) (inventory.EntityID, bool) {
	pod, ok := v.unitOf(effect)
	if !ok {
		return inventory.EntityID{}, false
	}
	text := strings.ToLower(v.unitErrorText(pod))
	for _, mention := range append(
		[]*regexp.Regexp{bracketedHost}, serviceMentions...) {
		for _, m := range mention.FindAllStringSubmatch(text, -1) {
			if call, ok := v.serviceNamed(m, pod); ok {
				return call.service, true
			}
		}
	}
	return inventory.EntityID{}, false
}
