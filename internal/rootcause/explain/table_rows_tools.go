package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// toolRows explain failures by the state of tools installed in the
// cluster (inventory/kube/tools.go): what a tool reports is evidence for
// kwatch's own incidents.
var toolRows = []Row{
	{
		// An object waits for a Secret that does not exist (a pod
		// that mounts it, an Ingress that serves it), and the object
		// that should make it reports why it cannot: the tool's own
		// failure is the cause, not the Secret's absence.
		Name: RuleProducerFailing,
		Cause: Side{Group: AnyGroup, Kind: AnyKind, Custom: true,
			Modes: []detection.Mode{
				detection.ModeCondition, detection.ModeNotReconciling}},
		Link: LinkProduces,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: append([]detection.Mode{detection.ModeImagePull},
				configModes...)},
		// Above config-missing-or-changed (0.7), which blames the
		// Secret for being absent.
		Prior: 0.8,
	},
}

// producerHops lead from a Secret that does not exist to the tool
// objects that should make it. An existing Secret was made: what its
// maker reports since then says nothing about the pods using it.
func (v *view) producerHops(id inventory.EntityID) []hop {
	if id.Kind != kube.KindSecret || v.s.Model.Exists(id) {
		return nil
	}
	return hopsTo(LinkProduces, v.s.Model.Related(
		id, inventory.Produces, inventory.Incoming)...)
}

// producerFailing reports a Secret that does not exist whose maker
// reports it cannot make it: a Certificate or an ExternalSecret that
// is not ready, a tool object that is not reconciled. Its absence is
// then the maker's failure seen from what uses it, and blaming the
// Secret would stop at the symptom.
func (v *view) producerFailing(id inventory.EntityID) bool {
	for _, h := range v.producerHops(id) {
		if v.makerFails(h.to, id) {
			return true
		}
	}
	return false
}

// makerFails reports a tool object that fails to make made. A maker
// that points at an object which does not exist is left out, as the
// missing object is the likelier cause and stays a candidate, unless
// the maker's own failed condition gives another reason.
func (v *view) makerFails(maker, made inventory.EntityID) bool {
	missing := v.missingDependencies(maker, made)
	for _, f := range v.s.Findings[maker] {
		if unhealthy(f) && anyModeMatches(toolFailModes, f.Mode) &&
			(len(missing) == 0 || ownReason(f, made, missing)) {
			return true
		}
	}
	return false
}

// ownReason reports a failure whose message speaks neither of the
// objects that do not exist, by name or kind, nor of the object it
// makes: the maker reached what it depends on and failed for a reason
// of its own (a certificate authority that refuses the order).
func ownReason(
	f detection.Finding, made inventory.EntityID,
	missing []inventory.EntityID,
) bool {
	message := strings.ToLower(evidenceValue(f, "message"))
	if message == "" || strings.Contains(message, string(made.Kind)) {
		return false
	}
	for _, id := range missing {
		if strings.Contains(message, strings.ToLower(id.Name)) ||
			strings.Contains(message, string(id.Kind)) {
			return false
		}
	}
	return true
}

// missingDependencies are the objects other than made that a tool
// object references and that do not exist. An object of a kind kwatch
// cannot read is not known to be missing.
func (v *view) missingDependencies(
	id, made inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, to := range v.s.Model.Related(
		id, inventory.References, inventory.Outgoing) {
		if to != made && !v.s.Model.Exists(to) &&
			v.s.verifiable(to.Kind) && !v.spelledWithoutGroup(to) {
			out = append(out, to)
		}
	}
	return out
}
