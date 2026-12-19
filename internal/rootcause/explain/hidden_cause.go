package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// HiddenCauseMaxConfidence caps a cause that blames no concrete fault
// while a Secret or ConfigMap the failing pods read is unreadable to
// kwatch. The hidden object may be the cause, so nothing is stated: the
// message says the cause is unknown and names what is unreadable.
const HiddenCauseMaxConfidence = ConfidenceFloor - 0.01

// hiddenBlindRows are the rows that blame a workload, a helper container
// or a registry for no more than the failure itself: they hold whether
// or not a configuration object caused it.
var hiddenBlindRows = map[string]bool{
	selfRow.Name:                  true,
	"helper-container-blocks-pod": true,
	"registry-refuses":            true,
	"owner-failing":               true,
}

// hiddenConfig lists what kwatch could not see where effect's cause
// might be, in plain words: the configuration objects effect reads and
// more. workload tells that the candidate is a workload.
func (v *view) hiddenConfig(
	effect inventory.EntityID, workload bool,
) []string {
	var out []string
	for _, id := range v.inputs[effect] {
		if (id.Kind == kube.KindSecret || id.Kind == kube.KindConfigMap) &&
			!v.s.verifiable(id.Kind) {
			out = append(out, rootcause.UnverifiedScope(id))
		}
	}
	out = append(out, v.hiddenInjector(effect)...)
	if workload {
		// Only a workload blamed for its own failure is blind to what
		// the table, its manager or the events could have said: any
		// other kind is named by a row of its own.
		out = append(out, v.hiddenByRow(effect)...)
		out = append(out, v.hiddenManager(effect)...)
		out = append(out, v.hiddenEvents(effect)...)
	}
	return rootcause.MergeUnverified(out)
}

// signalKinds names the kinds that make an error class when a row
// blames any kind for it.
var signalKinds = map[Signal][]inventory.Kind{
	SignalWebhook: {kube.KindValidatingHook, kube.KindMutatingWebhook},
}

// hiddenByRow lists the unreadable kinds the table says could explain
// effect: a row whose cause is a kind kwatch cannot see and whose
// effect side matches on an error signal. The failure then reads as
// that kind would make it, so the kind may be why and is not checked.
func (v *view) hiddenByRow(effect inventory.EntityID) []string {
	st := v.effectState(effect)
	var out []string
	for _, row := range propagation {
		if row.Effect.Signal == "" {
			continue
		}
		kinds := []inventory.Kind{row.Cause.Kind}
		if row.Cause.Kind == AnyKind {
			kinds = signalKinds[row.Effect.Signal]
		}
		if _, ok := row.Effect.matches(st); !ok {
			continue
		}
		for _, kind := range kinds {
			if !v.s.verifiable(kind) {
				out = append(out, rootcause.UnverifiedScope(
					inventory.EntityID{Kind: kind}))
			}
		}
	}
	return out
}

// blindToHiddenCause reports a candidate that covers failures reading
// an unreadable configuration object, whose every cover is generic and
// which has no discriminating proof. It records what is unreadable.
func (v *view) blindToHiddenCause(c *candidate, got []Contribution) bool {
	// A registry named by the errors is no proof against a missing
	// login: both read the same.
	for _, g := range got {
		if g.Weight > 0 && discriminating[g.Code] &&
			c.id.Kind != kube.KindRegistry &&
			!slices.Contains(kube.WorkloadKinds, c.id.Kind) {
			return false
		}
	}
	var notes []string
	workload := slices.Contains(kube.WorkloadKinds, c.id.Kind)
	for _, effect := range c.direct() {
		how := c.covers[effect]

		if how.derived {
			continue
		}
		if !genericCover(how) {
			return false
		}
		notes = append(notes, v.hiddenConfig(effect, workload)...)
	}
	if len(notes) == 0 {
		return false
	}
	for _, effect := range c.direct() {
		v.unverified[effect] = rootcause.MergeUnverified(
			v.unverified[effect], notes)
	}
	return true
}

// genericCover reports a cover that blames no concrete fault: the
// failure's own owner by default, or an edit or creation.
func genericCover(how coverage) bool {
	if hiddenBlindRows[how.match.row.Name] {
		return true
	}
	mode := how.match.causeMode
	return mode.Within(ModeSpecChanged) || mode.Within(ModeCreated) ||
		mode.Within(ModeChanged)
}

// hiddenInjector lists the mutating webhook configurations when they
// are unreadable and effect is a pod that fails to pull an image its
// workload's template does not name: only a webhook can have added it.
func (v *view) hiddenInjector(effect inventory.EntityID) []string {
	if v.s.verifiable(kube.KindMutatingWebhook) ||
		!v.hasMode(effect, []detection.Mode{detection.ModeImagePull}) {
		return nil
	}
	pod, ok := v.podOf(effect)
	if !ok || !v.pullsUntemplatedImage(pod) {
		return nil
	}
	return []string{rootcause.UnverifiedScope(
		inventory.EntityID{Kind: kube.KindMutatingWebhook})}
}

// hiddenManager lists the kinds of the objects that deploy or manage
// effect's workload when kwatch cannot read them: a rollout of a
// workload a release or an operator owns is that owner's doing, and the
// owner is not there to be checked.
func (v *view) hiddenManager(effect inventory.EntityID) []string {
	var out []string
	ids := []inventory.EntityID{effect}
	if pod, ok := v.podOf(effect); ok {
		ids = append(ids, pod, rootcause.TopOwner(v.s.Model, pod))
	}
	for _, id := range ids {
		for _, rel := range []inventory.RelationType{
			inventory.DeployedBy, inventory.ManagedBy} {
			for _, to := range v.s.Model.Related(
				id, rel, inventory.Outgoing) {
				if !v.s.verifiable(to.Kind) {
					out = append(out, rootcause.UnverifiedScope(
						inventory.EntityID{Kind: to.Kind}))
				}
			}
		}
	}
	return out
}

// eventBorneModes are the failures whose cause the cluster states in
// an event: a refused create or a pull the registry answered.
var eventBorneModes = []detection.Mode{
	detection.ModeImagePull, detection.ModeFailedCreate,
	detection.ModeReplicaFailure, detection.ModeReplicaSetCreateError,
}

// hiddenEvents lists the events when kwatch cannot read them and effect
// fails in a way only an event explains: the words that name the cause
// are not there to read.
func (v *view) hiddenEvents(effect inventory.EntityID) []string {
	if v.s.verifiable(kube.KindEvent) ||
		!v.hasMode(effect, eventBorneModes) {
		return nil
	}
	return []string{rootcause.UnverifiedScope(
		inventory.EntityID{Kind: kube.KindEvent})}
}
