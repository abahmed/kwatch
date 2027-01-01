package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Every node hands out pod addresses from a range of its own. When the
// network plugin says that range is used up, no new pod starts there,
// whoever owns it: the error alone names the node. Errors that a node
// may or may not be behind need a replica that runs elsewhere
// (nodeLocalMarkers).

// noPodAddressText is a node with no pod address left to give.
var noPodAddressText = regexp.MustCompile(
	`no ip addresses available in (?:range|network)|` +
		`failed to allocate for range`)

var nodeSetupRules = []Rule{{
	Row: Row{Name: RuleNodeNoPodAddress,
		Cause: Side{Kind: kube.KindNode}, Link: LinkRunsOn,
		Effect: podSide(append([]detection.Mode{
			detection.ModeNetwork}, podFailures...)...),
		Prior: 0.8, Stated: true},
	When: func(v *view, _, effect inventory.EntityID) bool {
		return !v.addressGiven(effect) &&
			(noPodAddressText.MatchString(v.failureText(effect)) ||
				v.agentOutOfAddresses(effect))
	},
	Says: "has no free pod address left",
}, {
	// Pods of several workloads that one node cannot set up, and no other
	// node fails to: what they have in common is that node's own set-up,
	// even when nothing else runs to compare it with. An agent seen
	// failing there is the finer answer (agentRows).
	Row: Row{Name: RuleNodeCannotStartPods,
		Cause: Side{Kind: kube.KindNode}, Link: LinkRunsOn,
		Effect: Side{Kind: kube.KindPod, Signal: SignalNodeAgent,
			Modes: setupEffectModes},
		Prior: 0.55, MinWorkloads: SharedMinWorkloads},
	When: setupFailsOnlyOn,
	Says: "cannot set up the pods it is given",
}}

// setupFailsOnlyOn reports a pod its node failed to set up, when it is
// the node's own trouble as far as anyone can tell: several workloads
// meet it there past the node's warm-up (setupStuck), no other node has
// it (a broken plugin release is every node's), and nothing finer is
// known, such as an agent that fails or is missing there, or the
// removal of the node the pods came from.
func setupFailsOnlyOn(v *view, node, effect inventory.EntityID) bool {
	pod, ok := v.podOf(effect)
	if !ok || !v.setupStuck(pod) || len(v.agentHops(pod)) > 0 ||
		len(v.removedNodeHops(pod)) > 0 {
		return false
	}
	var failing []inventory.EntityID
	for _, other := range v.dependents(node) {
		if v.setupStuck(other) {
			failing = append(failing, other)
		}
	}
	if v.workloadsOf(failing) < SharedMinWorkloads {
		return false
	}
	for _, other := range v.s.Model.Entities(kube.KindNode) {
		if other != node && anyMember(v.dependents(other), v.setupStuck) {
			return false
		}
	}
	return true
}

// addressGiven reports a pod whose containers started at or after its
// last error naming a used-up range or another set-up failure, as
// setupOver does: the node gave it an address, so the old errors do not
// explain what fails now.
func (v *view) addressGiven(effect inventory.EntityID) bool {
	pod, ok := v.podOf(effect)
	if !ok {
		return false
	}
	e, ok := v.s.Model.Entity(pod)
	if !ok {
		return false
	}
	started, ok := attrTime(e, kube.AttrContainersStarted)
	if !ok {
		return false
	}
	last, _ := v.lastSetupNote(pod)
	for _, note := range v.s.Model.Notes(pod, v.since) {
		if note.At.After(last) && noPodAddressText.MatchString(
			strings.ToLower(note.Message)) {
			last = note.At
		}
	}
	return !last.IsZero() && !started.Before(last)
}

// setupFails reports a failing pod whose error names what a node's agent
// does for it, and that has not started since (setupOver).
func (v *view) setupFails(pod inventory.EntityID) bool {
	return v.unitFailing(pod) && !v.setupOver(pod) &&
		hasSignal(SignalNodeAgent, v.unitErrorText(pod))
}

// stated reports a candidate that every failure it covers names in its
// own error (Row.Stated). The workload of such a failure, which only
// sums it up, writes no error of its own.
func (c *candidate) stated() bool {
	direct := false
	for _, how := range c.covers {
		if how.derived {
			continue
		}
		if !how.match.row.Stated {
			return false
		}
		direct = true
	}
	return direct
}
