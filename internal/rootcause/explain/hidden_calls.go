package explain

import (
	"net/netip"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// callKinds are the kinds that tell what a name or an address a pod
// calls stands for: the Service that owns it and the endpoint slices
// that list the pods behind it.
var callKinds = []inventory.Kind{kube.KindService, kube.KindEndpointSlice}

// hiddenCallKinds names, in plain words, the call kinds kwatch cannot
// see.
func (v *view) hiddenCallKinds() []string {
	var out []string
	for _, kind := range callKinds {
		if !v.s.verifiable(kind) {
			out = append(out, rootcause.UnverifiedScope(
				inventory.EntityID{Kind: kind}))
		}
	}
	return out
}

// blindToHiddenCalls reports a candidate that stands on the words of a
// call alone while the Services or endpoint slices that would say what
// it calls are unreadable: a dependency a log names, or a private
// address nothing else explains. The callee may be a workload kwatch
// would have blamed, so nothing is stated: the message says the cause
// is unknown and names what is unreadable. It records that on the
// failures the candidate covers.
func (v *view) blindToHiddenCalls(c *candidate) bool {
	hidden := v.hiddenCallKinds()
	if len(hidden) == 0 ||
		!dependencyLogOnly(c) && !clusterEndpoint(c.id) {
		return false
	}
	for _, effect := range c.direct() {
		v.unverified[effect] = rootcause.MergeUnverified(
			v.unverified[effect], hidden)
	}
	return true
}

// privateEndpoint reports an external endpoint named by an address
// that only a cluster uses: a Service's cluster IP or a pod's IP reads
// as an outside host when the objects that own it cannot be listed.
func privateEndpoint(id inventory.EntityID) bool {
	if id.Kind != KindExternalEndpoint {
		return false
	}
	addr, err := netip.ParseAddr(endpointHost(id.Name))
	return err == nil && (addr.IsPrivate() || cgnat.Contains(addr))
}

// clusterEndpoint reports an external endpoint that may be a Service or
// pod: a private address, or a name only the cluster resolves, such as
// one with no domain ("postgres").
func clusterEndpoint(id inventory.EntityID) bool {
	if id.Kind != KindExternalEndpoint {
		return false
	}
	host := endpointHost(id.Name)
	return privateEndpoint(id) || clusterLocal(host) ||
		!strings.ContainsAny(host, ".:")
}

// cgnat is the shared address space some clusters use for pods.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")
