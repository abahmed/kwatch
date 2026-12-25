package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Some candidates only repeat, in Kubernetes' words, a state another
// object causes: the scheduler says no volume can be bound because the
// claim waits on a node that is gone, a Service has no endpoint because
// the pods behind it fail. When that object is known from the cluster's
// current state, it is the cause, whether or not kwatch saw it change.

// volumeBindReason is the scheduler's reason for a pod whose volume
// cannot be bound anywhere.
const volumeBindReason = "didn't find available persistent volumes to bind"

// scoreFinerKnown vetoes a candidate that repeats a state whose cause is
// known.
func scoreFinerKnown(v *view, c *candidate) outcome {
	if c.isSelf() && v.onlyCallsUnready(c) {
		return outcome{veto: "its errors are calls to a Service whose " +
			"pods are not ready"}
	}
	switch c.id.Kind {
	case KindScheduling:
		if c.id.Name == volumeBindReason && v.allWaitOnGoneNode(c.others()) {
			return outcome{veto: "the claim waits on a node that is " +
				"not there any more"}
		}
	case kube.KindService:
		if noEndpointRows[c.bestMatch().match.row.Name] &&
			(v.backendsFailing(c.id) || v.backendsNotReady(c.id)) {
			return outcome{veto: "it has no endpoint because the pods " +
				"behind it are not ready"}
		}
		if noEndpointRows[c.bestMatch().match.row.Name] &&
			v.onlyLookedUp(c) {
			return outcome{veto: "its name did not resolve, and a " +
				"Service resolves with or without endpoints"}
		}
	}
	return outcome{}
}

// onlyCallsUnready reports a workload that did not change, whose every
// failure is a call to a Service whose pods are not ready, and which
// something outside it explains.
func (v *view) onlyCallsUnready(c *candidate) bool {
	if len(v.changesOf(c.id)) > 0 {
		return false
	}
	effects := c.others()
	for _, effect := range effects {
		call, ok := v.clusterCallOf(effect)
		if !ok || call.cascade || !v.explainedOutside[effect] ||
			!v.backendsNotReady(call.service) {
			return false
		}
	}
	return len(effects) > 0
}

// noEndpointRows blame a Service only for having no endpoint.
var noEndpointRows = map[string]bool{
	"called-service-no-endpoints": true, "init-waits-on-service": true}

// onlyLookedUp reports a Service with an address of its own that every
// failure it would explain failed to look up. Its name resolves to that
// address whatever is behind it, so the lookup failed for another
// reason. A headless Service has only its pods' addresses to give.
func (v *view) onlyLookedUp(c *candidate) bool {
	e, ok := v.s.Model.Entity(c.id)
	if !ok || attrText(e, kube.AttrClusterIP) == "" {
		return false
	}
	effects := c.direct()
	for _, effect := range effects {
		if service, ok := v.lookedUpService(effect); !ok ||
			service != c.id {
			return false
		}
	}
	return len(effects) > 0
}

// lookedUpService is the Service of the cluster whose name a failure's
// error says did not resolve.
func (v *view) lookedUpService(
	effect inventory.EntityID,
) (inventory.EntityID, bool) {
	unit, ok := v.unitOf(effect)
	if !ok {
		return inventory.EntityID{}, false
	}
	host := lookedUpHost(strings.ToLower(v.unitErrorText(unit)))
	if host == "" {
		return inventory.EntityID{}, false
	}
	return clusterServiceID(host, unit)
}

// lookupsNamedServices reports pods that each failed to look up a Service
// that exists and has an address of its own.
func (v *view) lookupsNamedServices(effects []inventory.EntityID) bool {
	pods := 0
	for _, effect := range effects {
		if effect.Kind != kube.KindPod && effect.Kind != kube.KindContainer {
			continue
		}
		service, ok := v.lookedUpService(effect)
		if !ok {
			return false
		}
		e, exists := v.s.Model.Entity(service)
		if !exists || attrText(e, kube.AttrClusterIP) == "" {
			return false
		}
		pods++
	}
	return pods > 0
}

// allWaitOnGoneNode reports pods that each mount a claim whose selected
// node is gone.
func (v *view) allWaitOnGoneNode(pods []inventory.EntityID) bool {
	for _, pod := range pods {
		claims := v.s.Model.Related(pod, inventory.Mounts,
			inventory.Outgoing)
		if !anyMember(claims, v.selectedNodeGone) {
			return false
		}
	}
	return len(pods) > 0
}

func init() {
	scorers = append(scorers, scorer{"finer-known", scoreFinerKnown})
}
