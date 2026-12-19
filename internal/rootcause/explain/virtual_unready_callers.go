package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A service whose database or cache stops answering often keeps running
// and turns unready instead of crashing: its readiness check waits on the
// call and times out. When kwatch's own probe of an endpoint the pods are
// configured to call fails too, that endpoint is the cause, not the
// autoscaler that adds replicas for the requests piling up. The probe is
// the proof, as for the unreachable row; the callers' own error text need
// not name it.

// LinkPodsCall is the link of an effect whose running, unready pods are
// configured to call the cause.
const LinkPodsCall LinkType = "pods-call"

var unreadyCallerRows = []Row{
	{
		// kwatch's own lookup of the endpoint fails: kwatch resolves
		// names through cluster DNS like any pod, and never reached
		// the endpoint.
		Name: RuleClusterDNSFailsProbe,
		Cause: Side{Kind: kindClusterDNS, Modes: []detection.Mode{
			detection.ModeUnavailable, detection.ModeActiveProbe,
			ModeResolution}},
		Link: LinkResolvesVia,
		Effect: Side{Kind: KindExternalEndpoint, Signal: SignalDNS,
			Modes: []detection.Mode{detection.ModeActiveProbe}},
		Prior: 0.7,
	},
	{
		// The pods themselves: up, unready, their checks timing out.
		Name: RuleExternalEndpointUnreadyCallers,
		Cause: Side{Kind: KindExternalEndpoint,
			Modes: []detection.Mode{detection.ModeActiveProbe}},
		Link: LinkCalls,
		// A pod of a new release while the previous one serves is the
		// release's: its old pods call the same endpoint.
		Effect: Side{Kind: kube.KindPod, Signal: SignalTimeout,
			NotNewRevision: true,
			Modes: []detection.Mode{detection.ModeNotReady,
				detection.ModeProbeReadiness}},
		Prior: 0.7,
	},
	{
		// The workload, before its pods have been unready long enough
		// to fail on their own: fewer replicas ready than it wants, and
		// those not ready are running and call the endpoint. Above the
		// autoscaler's own unavailable row: the probe proves more than a
		// count of replicas does.
		Name: RuleExternalEndpointUnavailableCallers,
		Cause: Side{Kind: KindExternalEndpoint,
			Modes: []detection.Mode{detection.ModeActiveProbe}},
		Link: LinkPodsCall,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{detection.ModeUnavailable}},
		Prior: 0.6,
	},
}

// unreadyCallHops lead from an unavailable workload to the external
// endpoints its running, unready pods are configured to call. A pod of a
// new release while the previous one serves is left out: the release is
// what differs. Each pod is a gate, so the walk is redone when one of them
// changes.
func (v *view) unreadyCallHops(id inventory.EntityID) []hop {
	if id.Kind == kube.KindPod ||
		!v.hasMode(id, []detection.Mode{detection.ModeUnavailable}) {
		return nil
	}
	seen := map[inventory.EntityID]bool{}
	var out []hop
	for _, pod := range v.podsUnder(id) {
		v.gate(id, pod)
		if !v.runningUnready(pod) || v.onNewRevision(pod) {
			continue
		}
		for _, to := range v.s.Model.Related(
			pod, inventory.Calls, inventory.Outgoing,
		) {
			if to.Kind == KindExternalEndpoint && !seen[to] {
				seen[to] = true
				out = append(out, hop{link: LinkPodsCall, to: to})
			}
		}
	}
	return out
}

// callsFromUnready reports a candidate that explains a workload through
// its running, unready pods (LinkPodsCall). Those pods are the row's
// evidence, so coverage counts them as failing before each has been
// unready long enough to fail on its own.
func callsFromUnready(c *candidate) bool {
	for _, how := range c.covers {
		if how.match.row.Link == LinkPodsCall {
			return true
		}
	}
	return false
}

// runningUnready reports a pod that runs and is not ready, and is not
// being deleted.
func (v *view) runningUnready(pod inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(pod)
	if !ok || attrText(e, kube.AttrPhase) != "Running" {
		return false
	}
	ready, known := attributeValue(e, kube.AttrReady).AsBool()
	deleting, _ := attributeValue(e, kube.AttrDeleting).AsBool()
	return known && !ready && !deleting
}

// ceilingRows are the rows that blame an autoscaler's ceiling.
var ceilingRows = map[string]bool{
	"autoscaling-limit": true, "autoscaling-limit-unavailable": true,
}

// scoreCeilingBehindDependency vetoes an autoscaler blamed for its
// ceiling while an endpoint that the workload it scales is configured to
// call fails kwatch's probe. "The limit is too low for the load" is then
// unproven: the requests may pile up waiting on that endpoint, and more
// replicas would not help.
func scoreCeilingBehindDependency(v *view, c *candidate) outcome {
	if c.id.Kind != kube.KindHPA || len(c.covers) == 0 {
		return outcome{}
	}
	for effect, how := range c.covers {
		if effect != c.id && !ceilingRows[how.match.row.Name] {
			return outcome{}
		}
	}
	if !v.scaledCallsFailing(c.id) {
		return outcome{}
	}
	return outcome{veto: "an endpoint its pods are configured to call " +
		"does not answer: more replicas would not help"}
}

// scaledCallsFailing reports whether a workload the autoscaler scales, or
// one of its pods, is configured to call an external endpoint that fails
// kwatch's probe.
func (v *view) scaledCallsFailing(hpa inventory.EntityID) bool {
	for _, target := range v.s.Model.Related(
		hpa, inventory.Scales, inventory.Outgoing,
	) {
		calls := v.templateCalls(target)
		for _, pod := range v.podsUnder(target) {
			calls = append(calls, v.s.Model.Related(
				pod, inventory.Calls, inventory.Outgoing)...)
		}
		for _, to := range calls {
			if to.Kind == KindExternalEndpoint && v.probeFails(to) {
				return true
			}
		}
	}
	return false
}

// templateCalls is what a workload's pod template is configured to call
// (kube.AttrTemplateCalls): known while its pods are not, as after a
// watch that dropped.
func (v *view) templateCalls(
	workload inventory.EntityID,
) []inventory.EntityID {
	attribute, ok := v.s.Model.Attribute(workload, kube.AttrTemplateCalls)
	if !ok {
		return nil
	}
	var out []inventory.EntityID
	for key := range strings.SplitSeq(attribute.Value.AsText(), ",") {
		if id, ok := inventory.ParseEntityID(key); ok {
			out = append(out, id)
		}
	}
	return out
}

// scoreLookupFails vetoes an endpoint whose probe fails on the name
// lookup while cluster DNS fails: kwatch never reached it, so it explains
// nothing, and its own failure is cluster DNS's (RuleClusterDNSFailsProbe).
func scoreLookupFails(v *view, c *candidate) outcome {
	if c.id.Kind != KindExternalEndpoint || !v.failing(kube.ClusterDNS) ||
		!hasSignal(SignalDNS, v.text(c.id)) {
		return outcome{}
	}
	return outcome{veto: "kwatch's own lookup of it fails while " +
		"cluster DNS fails"}
}

func init() {
	scorers = append(scorers, scorer{"lookup-fails", scoreLookupFails},
		scorer{"ceiling-behind-dependency", scoreCeilingBehindDependency})
}
