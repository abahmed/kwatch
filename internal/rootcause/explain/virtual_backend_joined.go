package explain

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ModeBackendJoined is a workload created behind a Service that another
// workload already served, since when part of the calls is refused. A
// finer mode names the Service, as for ModeBackendsFailing.
const ModeBackendJoined detection.Mode = "BackendJoined"

// backendJoinedRow blames a workload whose pods carry the labels of
// someone else's Service.
var backendJoinedRow = badAnswerRow(RuleCalledServiceJoined,
	ModeBackendJoined)

// joinedCause reports a candidate blamed as the other side of the call:
// that a new workload does not cause the refusals of its own calls says
// nothing about the calls it refuses.
func joinedCause(c *candidate) bool {
	return c.bestMatch().match.row.Name == RuleCalledServiceJoined
}

// joinedAndRefuses reports a workload that began to receive the calls of
// the Service shortly before they were refused, and that does not say it
// listens on the called port. The Service has ready endpoints and the
// workloads that served it before did not change since they were made and
// do not fail, so they cannot be what refuses.
func (v *view) joinedAndRefuses(
	id, effect inventory.EntityID, call clusterCall,
) bool {
	if !slices.Contains(workloadKinds, id.Kind) ||
		!mayBeRefused(call) || v.noReadyEndpoints(call.service) ||
		v.lostPort(call) || v.unserved(call) ||
		!v.createdBefore(id, effect) || v.declaresTarget(id, call) {
		return false
	}
	served := false
	for _, owner := range v.ownersOfPods(call.service) {
		if owner == id {
			continue
		}
		if !v.settledBefore(owner, id) ||
			v.backendFails(owner, call.service) {
			return false
		}
		served = true
	}
	return served
}

// backendJoined reports a Service that a new workload joined, which
// refuses the calls effect makes to it (joinedAndRefuses).
func (v *view) backendJoined(service, effect inventory.EntityID) bool {
	call, ok := v.clusterCallOf(effect)
	return ok && call.service == service && slices.ContainsFunc(
		v.ownersOfPods(service), func(id inventory.EntityID) bool {
			return v.joinedAndRefuses(id, effect, call)
		})
}

// failedOtherwise are words that say a call failed another way than refused.
var failedOtherwise = regexp.MustCompile(failtext.Timeout + `|` +
	failtext.NoRoute)

// mayBeRefused reports a call that was refused, or one the program only
// says it "cannot connect" for: the same refusal in its own words, which
// a later crash may quote instead.
func mayBeRefused(call clusterCall) bool {
	line := strings.ToLower(call.line)
	return call.class == endpointRefused ||
		call.class == endpointUnreachable && !failedOtherwise.MatchString(line)
}

// settledBefore reports a workload with no change in the causal window,
// or none but its creation, well before newcomer was created.
func (v *view) settledBefore(owner, newcomer inventory.EntityID) bool {
	changes := v.changesOf(owner)
	if len(changes) == 0 {
		return true
	}
	born := v.bornAt(newcomer)
	return v.onlyCreated(owner) && !replacedAnother(changes) &&
		born.ok && born.t.Sub(changes[len(changes)-1].At) > TemporalSlack
}

// createdBefore reports a workload that was created, for the first time,
// inside the causal window and before the effect began.
func (v *view) createdBefore(id, effect inventory.EntityID) bool {
	if replacedAnother(v.changesOf(id)) {
		return false
	}
	born := v.bornAt(id)
	return born.ok && !born.t.Before(v.changeFrom(id)) &&
		!born.t.After(v.startOf(effect).t.Add(TemporalSlack))
}

// bornAt is when id was created: the change kwatch saw, or the time the
// object carries when kwatch was installed later.
func (v *view) bornAt(id inventory.EntityID) timeValue {
	for _, change := range v.changesOf(id) {
		if change.Created {
			return timeValue{t: change.At, ok: true}
		}
	}
	entity, ok := v.s.Model.Entity(id)
	if !ok {
		return timeValue{}
	}
	created := attributeTime(entity, kube.AttrCreated)
	return timeValue{t: created, ok: !created.IsZero()}
}

// declaresTarget reports a workload with a pod that declares the port
// the call is sent to. One that declares none does not say.
func (v *view) declaresTarget(
	id inventory.EntityID, call clusterCall,
) bool {
	service, ok := v.s.Model.Entity(call.service)
	if !ok {
		return false
	}
	target := targetTextOf(service, call.port)
	for _, pod := range v.podsBehind(id) {
		entity, ok := v.s.Model.Entity(pod)
		if !ok {
			continue
		}
		if slices.Contains(v.podPorts(pod), target) {
			return true
		}
		for _, port := range strings.Split(
			attrText(entity, kube.AttrPodPorts), ",") {
			name, _, _ := strings.Cut(port, "=")
			if name != "" && name == target {
				return true
			}
		}
	}
	return false
}
