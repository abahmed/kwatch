package explain

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// upstreamRow says which kinds a row's conclusion rests on: the object
// a row blames is in the state it is in because of them. When one of
// them is unreadable the row still matches what kwatch sees, but the
// state may be that kind's doing.
type upstreamRow struct {
	row string
	// cause limits the entry to rows whose blamed object is of this
	// kind, for a row that blames any kind; empty takes every kind.
	cause inventory.Kind
	// signal limits the entry to failures whose own error says so; empty
	// takes any failure.
	signal Signal
	// when limits the entry to a blamed object it accepts; nil takes
	// every object.
	when func(inventory.EntityID) bool
	// whenCause is when with what the view knows of the blamed object.
	whenCause func(*view, inventory.EntityID) bool
	// whenFailure limits the entry to failures it accepts; nil takes
	// every failure.
	whenFailure func(*view, inventory.EntityID) bool
	// whenBoth limits the entry to a blamed object and a failure it
	// accepts together; nil takes every pair.
	whenBoth func(v *view, cause, effect inventory.EntityID) bool
	// unproved limits the entry to a candidate that no revision or value
	// of its own proves (provedByRelease).
	unproved bool
	// kinds are the kinds the row's blamed object depends on.
	kinds []inventory.Kind
	// policyDoubt takes the network policies, unreadable or with a
	// change kwatch missed (hidden_missed_change.go), in place of kinds.
	policyDoubt bool
}

// calledKinds are the kinds behind a call that reaches a Service: the
// Service, the endpoint slices that list its pods and the network
// policies that let the call through.
var calledKinds = []inventory.Kind{kube.KindService,
	kube.KindEndpointSlice, kube.KindNetworkPolicy}

// configValueKinds are the kinds that hold the values pods read.
var configValueKinds = []inventory.Kind{kube.KindConfigMap,
	kube.KindSecret}

// hiddenUpstream is the table of rows and the kinds they depend on.
var hiddenUpstream = withProducerUpstream([]upstreamRow{
	// An API that does not answer, or a webhook that rejects, is so
	// because of the Service behind it, its pods or a policy.
	{row: "metrics-api-down", kinds: calledKinds},
	{row: "metrics-api-down", whenFailure: (*view).metricsBackendFails,
		kinds: configValueKinds},
	{row: "apiservice-unavailable", kinds: calledKinds},
	{row: RuleWebhookRejects, kinds: calledKinds},
	// A Service that is gone went with the release that deployed it.
	{row: "webhook-backend-missing",
		kinds: []inventory.Kind{kube.KindHelmRelease}},
	// A Service with no endpoints may have been scaled to none.
	{row: RuleServiceNoEndpoints,
		kinds: []inventory.Kind{kube.KindHPA}},
	// DNS servers that run but do not answer, or a cluster DNS that
	// fails: the Service clients dial and the roles the servers read
	// the cluster with.
	{row: RowDNSServing, kinds: []inventory.Kind{kube.KindService}},
	{row: "cluster-dns-failing", kinds: []inventory.Kind{
		kube.KindService, kube.KindClusterRole,
		kube.KindClusterRoleBinding}},
	// A liveness probe that kills the pod before it is ready, and a
	// route edit, name a call that the Service it reaches may explain.
	{row: RuleLivenessKillsBeforeReady,
		kinds: []inventory.Kind{kube.KindService}},
	{row: RuleOwnChange, cause: kube.KindHTTPRoute,
		kinds: []inventory.Kind{kube.KindService}},
	// A claim that cannot be used is so for what its class and the
	// events of the cluster say.
	{row: "claim-not-usable", kinds: []inventory.Kind{
		kube.KindStorageClass, kube.KindEvent}},
	// A scheduler that names volumes blames what the claims hold.
	{row: "scheduler-capacity", when: namesVolume,
		kinds: []inventory.Kind{kube.KindPVC, kube.KindPV}},
	// A crashing node agent may be the node's network, which the
	// events of the cluster say.
	{row: "node-agent-failing",
		kinds: []inventory.Kind{kube.KindEvent}},
	// Pods that only share a node, while the events that tell what
	// went wrong on them are unreadable.
	{row: "shared-node", kinds: []inventory.Kind{kube.KindEvent}},
	// An error shared by pods that dial a Service says nothing of why
	// the Service does not answer.
	{row: "shared-failure-signature",
		whenBoth: (*view).signatureCallsCluster, kinds: callKinds},
	// A caller whose log names a dependency it cannot reach: a policy
	// may cut the call as well as the dependency's own state.
	{row: DependencyLogRow, policyDoubt: true},
	// A called workload blamed for its saturation is no better placed.
	{row: RuleCalledServiceBackendsSaturated, policyDoubt: true},
	// A namespace blamed for refusing a part its owner's template does
	// not declare: only a mutating webhook adds one, so an unreadable
	// webhook list may be why.
	{row: "pod-security-rejects", signal: SignalPodSecurity,
		whenFailure: (*view).refusesAddedPart,
		kinds:       []inventory.Kind{kube.KindMutatingWebhook}},
	// An edited role stands for a refusal only as far as the bindings
	// say that the account holds it.
	{row: "rbac-change", when: isRole, kinds: []inventory.Kind{
		"rolebinding", "clusterrolebinding"}},
	// A node whose network reports a fault, beside calls that a policy
	// may cut: whom they call and what lets them through tell the two
	// apart.
	{row: RuleNodeNetworkFault, kinds: calledKinds},
	// A release whose pods cannot reach something in the cluster: what
	// they call may be down whatever the release holds
	// (scorer_callee_down.go), unless its revisions prove it.
	{row: RuleRollout, unproved: true,
		whenFailure: (*view).failsOnClusterCall, kinds: callKinds},
	// A restart runs what ran before with its config read again: what the
	// config holds now is what broke it.
	{row: RuleRollout, whenFailure: (*view).onlyRestarted,
		kinds: configValueKinds},
	{row: RuleCalledServiceBackendsFailing,
		whenCause: (*view).onlyRestarted, kinds: configValueKinds},
	// A port that no Service has may come from a config the pods read.
	{row: RuleCallsUnservedPort, whenFailure: (*view).readsConfig,
		kinds: configValueKinds},
	// A route whose requests fail since its edit: whether the Services
	// behind it have any pod is what the endpoint slices say.
	{row: RuleGatewayConfigEdited,
		kinds: []inventory.Kind{kube.KindEndpointSlice}},
	// A Secret that is missing or rewritten may be its maker's doing: a
	// Certificate or an ExternalSecret that kwatch cannot read.
	{row: RuleConfigMissingOrChanged, cause: kube.KindSecret,
		kinds: secretMakerKinds},
	// An edited ConfigMap beside a failed connection: a policy may cut
	// it as well.
	{row: RuleConfigMapMissingOrChanged, signal: SignalConnection,
		kinds: []inventory.Kind{kube.KindNetworkPolicy}},
})

// withProducerUpstream adds, for each kind of a tool that makes an object
// and names another it depends on (a Certificate and its issuer), that a
// failing maker blamed for the pods that wait for its product rests on
// the object it depends on: if kwatch cannot read it, that object may be
// the cause.
func withProducerUpstream(rows []upstreamRow) []upstreamRow {
	for _, tool := range kube.Tools {
		for _, p := range tool.Products {
			for _, use := range tool.Uses {
				if use.Kind == p.Kind {
					rows = append(rows, upstreamRow{
						row: RuleProducerFailing, cause: p.Kind,
						kinds: use.Targets})
				}
			}
		}
	}
	return rows
}

// secretMakerKinds are the kinds of the tools that make a Secret,
// including those whose spec names what they make (an export to a
// Secret or a ConfigMap).
var secretMakerKinds = func() []inventory.Kind {
	var out []inventory.Kind
	for _, tool := range kube.Tools {
		for _, p := range tool.Products {
			if p.Kind != "" && p.MayMake(kube.KindSecret) &&
				!slices.Contains(out, p.Kind) {
				out = append(out, p.Kind)
			}
		}
	}
	return out
}()

// namesVolume reports a scheduler message about volumes.
func namesVolume(id inventory.EntityID) bool {
	return strings.Contains(strings.ToLower(id.Name), "volume")
}

// signatureCallsCluster reports an error signature that names a
// Service of the cluster or a private address as the host of a call:
// in the signature, or in the error a failure it covers wrote. The
// signature holds "<ip>" for an address and "#" for the port of a
// short name, so only the error as written shows them.
func (v *view) signatureCallsCluster(cause, effect inventory.EntityID) bool {
	if namesClusterCall(cause) {
		return true
	}
	ids := []inventory.EntityID{effect}
	if effect.Kind == kube.KindPod {
		ids = append(ids, v.s.Model.Related(effect, inventory.PartOf,
			inventory.Incoming)...)
	}
	for _, id := range ids {
		for _, text := range v.s.ownTexts(id) {
			if callsClusterHost(text) &&
				signatureName(normalizeSignature(text)) == cause.Name {
				return true
			}
		}
	}
	return false
}

// callsClusterHost reports an error whose failed call went to a
// Service of the cluster or a private address. A host without a dot
// ("pg:5432") is a Service's short name, as clusterEndpoint counts it;
// localhost is the pod itself.
func callsClusterHost(text string) bool {
	call, ok := endpointIn(text)
	return ok && !localHosts[endpointHost(call.endpoint)] &&
		clusterEndpoint(inventory.EntityID{Kind: KindExternalEndpoint,
			Name: call.endpoint})
}

// namesClusterCall reports an error signature that names a Service of
// the cluster or a private address as the host of a call.
func namesClusterCall(id inventory.EntityID) bool {
	for _, word := range strings.Fields(strings.ToLower(id.Name)) {
		host := endpointHost(strings.Trim(word, "():,\"'"))
		if host != "" && !localHosts[host] && (clusterLocal(host) ||
			privateEndpoint(inventory.EntityID{
				Kind: KindExternalEndpoint, Name: host})) {
			return true
		}
	}
	return false
}
