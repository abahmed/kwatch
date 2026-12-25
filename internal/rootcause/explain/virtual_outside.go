package explain

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Causes outside the cluster. Kubernetes holds no object for a payment
// provider or a managed database; what is known of one is how the calls to
// it fail, who makes them and since when. Three things make it the cause
// rather than its caller: other workloads fail on it too, one that called
// it fine for long fails on it with nothing changed, or many addresses
// stopped answering together, which is the cluster's way out.

// ClusterEgress is the way calls leave the cluster: its NAT gateway,
// proxy or firewall. No object stands for it.
var ClusterEgress = inventory.CoreID(kube.KindClusterEgress, "",
	"cluster-egress")

const (
	// ModeEgressDown is a cluster whose calls to several addresses
	// outside it get no answer.
	ModeEgressDown detection.Mode = "EgressDown"
	// ModeEndpointStopped is an endpoint that failed a workload which had
	// called it fine for long. A finer mode says how, as for
	// ModeEndpointFailing.
	ModeEndpointStopped detection.Mode = "EndpointStopped"
)

const (
	// calledFineFor is how long a caller must have run before its calls
	// began to fail, for its own settings to be past doubt.
	calledFineFor = 30 * time.Minute
	// egressHosts is how many hosts must stop answering together.
	egressHosts = 3
	// egressWindow is how far apart those failures may begin.
	egressWindow = 5 * time.Minute
)

// outsideRows blame what is outside the cluster.
var outsideRows = []Row{
	{
		Name: RuleExternalEndpointFailing,
		Cause: Side{Kind: KindExternalEndpoint,
			Modes: []detection.Mode{ModeEndpointFailing}},
		Link: LinkCalls,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: loggedCalls},
		Prior: 0.65, MinWorkloads: EndpointMinWorkloads,
	},
	{
		Name: RuleExternalEndpointStopped,
		Cause: Side{Kind: KindExternalEndpoint,
			Modes: []detection.Mode{ModeEndpointStopped}},
		Link: LinkCalls,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: append(slices.Clone(stalledFailures), loggedCalls...)},
		// Over the workload's own fault, under a stated certainty.
		Prior: 0.58,
	},
	{
		Name: RuleClusterEgressDown,
		Cause: Side{Kind: kube.KindClusterEgress,
			Modes: []detection.Mode{ModeEgressDown}},
		Link: LinkCalls,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: append(slices.Clone(stalledFailures), loggedCalls...)},
		Prior: 0.75, MinWorkloads: EndpointMinWorkloads,
	},
}

// outsideCall is one failing call to an address outside the cluster.
type outsideCall struct {
	endpointCall
	workload inventory.EntityID
	node     inventory.EntityID
	began    time.Time
}

// loggedOutsideCall is the endpoint outside the cluster that the log of a
// Ready workload says its calls fail on.
func (v *view) loggedOutsideCall(
	id inventory.EntityID,
) (endpointCall, bool) {
	pod, ok := v.loggedCaller(id)
	if !ok {
		return endpointCall{}, false
	}
	for _, f := range v.s.Findings[id] {
		if f.Mode != detection.ModeLogCallFailing {
			continue
		}
		for _, text := range v.evidenceTexts(f) {
			call, ok := endpointIn(text)
			if ok && !v.inCluster(endpointHost(call.endpoint), pod) {
				return call, true
			}
		}
	}
	return endpointCall{}, false
}

// outsideHops lead from a caller to the endpoint it fails on and, when
// others outside fail too, to the cluster's way out.
func (v *view) outsideHops(
	caller inventory.EntityID, endpoint string,
) []hop {
	hops := hopsTo(LinkCalls, inventory.CoreID(
		KindExternalEndpoint, "", endpoint))
	if v.outsideUnreachable(caller) {
		hops = append(hops, hopsTo(LinkCalls, ClusterEgress)...)
	}
	return hops
}

// outsideCalls are the failing calls of every workload.
func (v *view) outsideCalls() []outsideCall {
	if v.outside != nil {
		return v.outside
	}
	v.outside = []outsideCall{}
	ids := sortedFindingIDs(v.s)
	for id := range v.s.Findings {
		if slices.Contains(kube.WorkloadKinds, id.Kind) {
			ids = append(ids, id)
		}
	}
	sortIDs(ids)
	for _, id := range ids {
		call, ok := v.callOf(id)
		if !ok {
			continue
		}
		pod, isPod := v.unitOf(id)
		if !isPod {
			pod, _ = v.loggedCaller(id)
		}
		node, _ := v.nodeOf(pod)
		v.outside = append(v.outside, outsideCall{endpointCall: call,
			workload: v.workloadOf(id), node: node,
			began: v.startOf(id).t})
	}
	return v.outside
}

// endpointMode is how an endpoint fails for the effect: for several
// workloads, or for the only one that calls it, which called it fine
// before.
func (v *view) endpointMode(
	endpoint, effect inventory.EntityID,
) detection.Mode {
	own := v.workloadOf(effect)
	for _, call := range v.outsideCalls() {
		if call.endpoint == endpoint.Name && call.workload != own {
			return ModeEndpointFailing
		}
	}
	if v.calledFineBefore(effect) {
		return ModeEndpointStopped
	}
	return ModeEndpointFailing
}

// calledFineBefore reports a caller whose pod kwatch saw run for long
// before its calls began to fail, with no change to its workload in
// between: the address and the credentials it uses had worked.
func (v *view) calledFineBefore(effect inventory.EntityID) bool {
	pod, ok := v.unitOf(effect)
	if !ok {
		if pod, ok = v.loggedCaller(effect); !ok {
			return false
		}
	}
	e, ok := v.s.Model.Entity(pod)
	if !ok {
		return false
	}
	created, known := attrTime(e, kube.AttrCreated)
	if v.s.Started.After(created) {
		created = v.s.Started
	}
	start := v.startOf(effect).t
	return known && !start.IsZero() &&
		start.Sub(created) >= calledFineFor &&
		len(v.changesOf(v.workloadOf(effect))) == 0
}

// outsideUnreachable reports a caller that gets no answer from outside
// while callers of other hosts, on more than one node, stopped getting
// one at about the same time. A host that refuses or answers with an
// error was reached, so it speaks against it.
func (v *view) outsideUnreachable(caller inventory.EntityID) bool {
	own, ok := v.callOf(caller)
	if !ok || own.class != endpointUnreachable {
		return false
	}
	start := v.startOf(caller).t
	hosts, nodes := map[string]bool{}, map[inventory.EntityID]bool{}
	for _, call := range v.outsideCalls() {
		if call.class == endpointErring || call.class == endpointRefused {
			return false
		}
		if call.class != endpointUnreachable || start.IsZero() ||
			absDuration(call.began.Sub(start)) > egressWindow {
			continue
		}
		hosts[siteOf(endpointHost(call.endpoint))] = true
		nodes[call.node] = true
	}
	return len(hosts) >= egressHosts &&
		(len(nodes) > 1 || len(v.s.Model.Entities(kube.KindNode)) < 2)
}

// siteOf is the last two labels of a domain name, so hosts of one
// provider count once. An address is its own site.
func siteOf(host string) string {
	if ipv4.MatchString(host) || strings.Contains(host, ":") {
		return host
	}
	labels := strings.Split(host, ".")
	return strings.Join(labels[max(0, len(labels)-2):], ".")
}
