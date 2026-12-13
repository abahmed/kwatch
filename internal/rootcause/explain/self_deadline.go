package explain

import (
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A Deployment reports ProgressDeadlineExceeded when its new pods are
// not available within spec.progressDeadlineSeconds. When the
// workload's own ready pods needed longer than that to become ready,
// the deadline is a start budget that is too short: the release is
// slow, not broken, and the Deployment carries ModeStartupBudgetShort
// itself. Without a ready pod nothing says how long a start takes, and
// nothing is assumed.

// deadlineConfigRow blames the Deployment's own deadline for the
// rollout it calls stuck. It is the same cause as a probe budget that
// is too short, read from the Deployment instead of a container, and
// it outranks a change of the Deployment (own-change), which explains
// the same failure with nothing to show but its timing.
var deadlineConfigRow = Row{
	Name: RuleStartupBudgetTooShort,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeStartupBudgetShort}},
	Link: LinkSelf,
	Effect: Side{Group: AnyGroup, Kind: kube.KindDeployment,
		Modes: []detection.Mode{detection.ModeRolloutStuck}},
	Prior: 0.75, Inside: true,
}

// deadlineConfigModes are the configuration faults of a Deployment
// whose rollout missed its progress deadline.
func (v *view) deadlineConfigModes(
	effect inventory.EntityID,
) []detection.Mode {
	if effect.Kind != kube.KindDeployment || !v.hasMode(effect,
		[]detection.Mode{detection.ModeRolloutStuck}) ||
		!v.deadlineShort(effect) {
		return nil
	}
	return []detection.Mode{ModeStartupBudgetShort}
}

// deadlineShort reports a Deployment whose progress deadline is shorter
// than the start its ready pods needed.
func (v *view) deadlineShort(deployment inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(deployment)
	if !ok {
		return false
	}
	deadline, ok := attrNumber(e, kube.AttrProgressDeadlineSeconds)
	if !ok {
		return false
	}
	needed, ok := v.workloadStartup(deployment)
	return ok && time.Duration(deadline)*time.Second < needed
}

// workloadStartup is the longest time a ready, healthy pod of the
// workload took from its start to ready. A pod whose containers
// restarted is not measured: its Ready time is that of a later start,
// so the gap from the pod's start says nothing about one start. A pod
// that crashes on its own (crashes) means the workload is broken, not
// slow: no measure then.
func (v *view) workloadStartup(
	root inventory.EntityID,
) (time.Duration, bool) {
	var longest time.Duration
	for _, pod := range v.podsUnder(root) {
		if v.crashes(pod) {
			return 0, false
		}
		if v.unitFailing(pod) || v.restarted(pod) {
			continue
		}
		if took, ok := startupOf(v.s.Model, pod); ok && took > longest {
			longest = took
		}
	}
	return longest, longest > 0
}

// crashes reports a pod that restarted and fails for a reason other
// than a probe: a container that exits by itself. A start a probe cut
// short is a budget too short, which is what is measured here.
func (v *view) crashes(pod inventory.EntityID) bool {
	if !v.restarted(pod) {
		return false
	}
	units := append([]inventory.EntityID{pod}, v.s.Model.Related(pod,
		inventory.PartOf, inventory.Incoming)...)
	for _, id := range units {
		for _, f := range v.s.Findings[id] {
			if unhealthy(f) && !probeMode(f.Mode) {
				return true
			}
		}
	}
	return false
}

// probeMode reports a failure that a probe found or caused.
func probeMode(mode detection.Mode) bool {
	return strings.HasPrefix(string(mode), "Probe.") ||
		mode == detection.ModeCrashLoopLiveness
}

// restarted reports a pod with a container that has restarted.
func (v *view) restarted(pod inventory.EntityID) bool {
	for _, c := range v.s.Model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		e, ok := v.s.Model.Entity(c)
		if !ok {
			continue
		}
		if n, ok := attrNumber(e, kube.AttrRestarts); ok && n > 0 {
			return true
		}
	}
	return false
}

// deadlineField is the Deployment field that holds the deadline.
const deadlineField = "spec.progressDeadlineSeconds"

// deadlinePlace is the progress deadline of a covered Deployment that
// is shorter than its pods' starts, when that is what the cause is.
func (s Snapshot) deadlinePlace(c Cause) *detection.Place {
	v := newView(s)
	for _, id := range placeEntities(c) {
		if id.Kind != kube.KindDeployment || !v.deadlineShort(id) {
			continue
		}
		e, _ := s.Model.Entity(id)
		deadline, _ := attrNumber(e, kube.AttrProgressDeadlineSeconds)
		return objectPlace(id, deadlineField,
			strconv.FormatFloat(deadline, 'f', -1, 64))
	}
	return nil
}

// BudgetUnchanged reports a start budget cause whose changes set no
// budget: a release that only made the rollout start is not what to
// undo when the budget is too short for every start, the old ones
// included. The change stays in the story (it started the pods); only
// undoing it is not offered. A change of a probe or of the deadline is
// what to undo. The caller asks only for a progress deadline cause
// (deadlinePlace): a probe budget that a release outgrew is that
// release's to undo.
func BudgetUnchanged(row string, changes []inventory.Change) bool {
	if row != RuleStartupBudgetTooShort {
		return false
	}
	for _, change := range changes {
		for _, field := range change.Fields {
			if field.Path == deadlineField ||
				strings.Contains(field.Path, "Probe") {
				return false
			}
		}
	}
	return true
}
