package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ModeCallsUnservedPort is a workload whose calls go to a port the Service
// they reach does not have, while nobody edited that Service.
const ModeCallsUnservedPort detection.Mode = "Config.CallsUnservedPort"

// calledPortRows blame a workload for the port it calls: once for pods
// that fail on it, once for Ready pods that only log it.
var calledPortRows = []Row{
	calledPortRow(Side{Kind: kube.KindPod, Modes: podFailures,
		Signal: SignalConnection}),
	calledPortRow(Side{Group: AnyGroup, Kind: AnyKind, Modes: loggedCalls,
		Signal: SignalConnection}),
}

func calledPortRow(effect Side) Row {
	return Row{
		Name: RuleCallsUnservedPort,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeCallsUnservedPort}},
		Link: LinkSelf, Effect: effect, Prior: 0.75, Inside: true,
	}
}

// calledPortModes is ModeCallsUnservedPort for a failure with such a call.
// A Service that was edited, or a config the workload loads that was, is
// the better cause and has rows of its own.
func (v *view) calledPortModes(effect inventory.EntityID) []detection.Mode {
	if !hasSignal(SignalConnection, v.errorText(effect)) {
		return nil
	}
	call, ok := v.unservedCall(effect)
	if !ok || len(v.partlyLoadedConfigs(effect)) > 0 ||
		v.repeatsCallOfAnother(effect, call) {
		return nil
	}
	for _, change := range v.changesOf(call.service) {
		if !change.Created {
			return nil
		}
	}
	return []detection.Mode{ModeCallsUnservedPort}
}

// unservedCall is effect's failed call to an existing Service on a port it
// does not have.
func (v *view) unservedCall(effect inventory.EntityID) (clusterCall, bool) {
	call, ok := v.clusterCallOf(effect)
	if !ok || !v.unserved(call) {
		return clusterCall{}, false
	}
	return call, true
}

// unserved reports a call to a port its Service, whose ports are known,
// does not have.
func (v *view) unserved(call clusterCall) bool {
	return !v.servesPort(call.service, call.port) &&
		len(v.publishedPorts(call.service)) > 0
}

// repeatsCallOfAnother reports a failure whose text is another workload's:
// a front end logs the whole error its back end answered with. The one
// whose settings hold the address made the call.
func (v *view) repeatsCallOfAnother(
	effect inventory.EntityID, call clusterCall,
) bool {
	if v.setToCall(effect, call) {
		return false
	}
	for id := range v.s.Findings {
		if id != effect && v.hasMode(id, loggedCalls) &&
			v.setToCall(id, call) {
			return true
		}
	}
	return false
}

// setToCall reports a workload or pod whose settings name the called
// Service and port.
func (v *view) setToCall(id inventory.EntityID, call clusterCall) bool {
	pod, ok := v.unitOf(id)
	if !ok {
		pod, ok = v.loggedCaller(id)
	}
	if !ok {
		return false
	}
	entity, ok := v.s.Model.Entity(pod)
	return ok && slices.Contains(kube.ServiceCalls(entity),
		kube.ServiceRef{Service: call.service, Port: call.port})
}
