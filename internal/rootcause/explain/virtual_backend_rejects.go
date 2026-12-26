package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ModeBackendRejects is a workload that answers its callers with an error
// or no longer accepts their credentials since it was released, while its
// own pods are Ready. A finer mode names the Service, as for
// ModeBackendsFailing.
const ModeBackendRejects detection.Mode = "BackendRejects"

// ModeBackendSilent is a workload that no longer answers its callers
// since it was released, while its own pods are Ready.
const ModeBackendSilent detection.Mode = "BackendSilent"

// ModeBackendConfigRejects is a ConfigMap or Secret that a workload
// behind the called Service loaded after an edit, and since when that
// workload no longer accepts its callers' credentials.
const ModeBackendConfigRejects detection.Mode = "BackendConfigRejects"

// backendRejectsRows blame a release that broke the callers, not itself.
var backendRejectsRows = []Row{
	badAnswerRow(RuleCalledServiceRejects, ModeBackendRejects),
	badAnswerRow(RuleCalledServiceSilent, ModeBackendSilent),
	badAnswerRow(RuleCalledServiceConfigRejects, ModeBackendConfigRejects),
	backendJoinedRow,
}

func badAnswerRow(name string, mode detection.Mode) Row {
	return Row{
		Name: name,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{mode}},
		Link: LinkBacks,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: append([]detection.Mode{
				detection.ModeLogCallFailing}, callerFailures...)},
		Prior: 0.65,
	}
}

// answersBadlySince is how a workload behind the called Service fails
// its callers since its release, or "": the release came before the
// effect's calls began to be answered with an error, or not at all. A
// scale or a bare restart is no release.
func (v *view) answersBadlySince(
	id, effect inventory.EntityID, call clusterCall,
) detection.Mode {
	mode := v.badAnswer(call)
	if id.Kind == kube.KindPod || isConfig(id) || mode == "" {
		return ""
	}
	start := v.startOf(effect).t
	changes := v.changesOf(id)
	for _, change := range changes {
		if change.Created && !replacedAnother(changes) {
			// It never answered these callers in another way.
			continue
		}
		if change.Classify() != inventory.ClassScale &&
			!OnlyRestarts(change) &&
			!change.At.After(start.Add(TemporalSlack)) {
			return mode
		}
	}
	return ""
}

// replacedAnother reports changes that hold the deletion of an earlier
// object of the same name: the new one may know other credentials.
func replacedAnother(changes []inventory.Change) bool {
	return slices.ContainsFunc(changes,
		func(c inventory.Change) bool { return c.Deleted })
}

// badAnswer is the mode of a backend whose Service answers the call
// badly while it has ready endpoints, or "".
func (v *view) badAnswer(call clusterCall) detection.Mode {
	switch call.class {
	case endpointDenied, endpointErring:
		return ModeBackendRejects
	case endpointUnreachable:
		// Nobody answers on a port the Service does not have, whatever
		// was released behind it: the caller has the wrong address.
		if !v.noReadyEndpoints(call.service) && !v.lostPort(call) &&
			!v.unserved(call) {
			return ModeBackendSilent
		}
	}
	return ""
}
