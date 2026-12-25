package explain

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// CallTargetWeight is the support a cause gets from the state of the
// Service the failed calls go to.
const CallTargetWeight = 0.05

// scorePortNotServed says that the calls of a workload that read an
// edited config go to a port their Service does not have: what the new
// content got wrong. Of a workload blamed for that port it says which.
func scorePortNotServed(v *view, c *candidate) outcome {
	if c.bestMatch().match.causeMode.Within(ModeCallsUnservedPort) {
		for _, effect := range c.direct() {
			if call, ok := v.unservedCall(effect); ok {
				return v.portNotServed(call)
			}
		}
	}
	for _, effect := range c.others() {
		if !v.hasMode(effect, loggedCalls) ||
			!slices.Contains(v.partlyLoadedConfigs(effect), c.id) {
			continue
		}
		if call, ok := v.unservedCall(effect); ok {
			return v.portNotServed(call)
		}
	}
	return outcome{}
}

func (v *view) portNotServed(call clusterCall) outcome {
	return outcome{weight: CallTargetWeight,
		code: rootcause.ProofPortNotServed, count: call.port,
		fields: append([]string{call.service.Name},
			v.publishedPorts(call.service)...),
		text: "the calls go to a port their Service does not have"}
}

// publishedPorts are the port numbers the Service has, in its order.
func (v *view) publishedPorts(service inventory.EntityID) []string {
	entity, ok := v.s.Model.Entity(service)
	if !ok {
		return nil
	}
	var out []string
	for _, entry := range strings.Split(
		attrText(entity, kube.AttrPorts), ",") {
		port, _, _ := strings.Cut(entry, "/")
		if port != "" && !slices.Contains(out, port) {
			out = append(out, port)
		}
	}
	return out
}

// scoreCalleeReady says that the Service behind a blocked call has ready
// endpoints: the policy stops the call, the callee is not down.
func scoreCalleeReady(v *view, c *candidate) outcome {
	if !c.bestMatch().match.causeMode.Within(ModeBlocksCall) {
		return outcome{}
	}
	for _, effect := range c.others() {
		pod, ok := v.unitOf(effect)
		if !ok {
			pod, ok = v.loggedCaller(effect)
		}
		if !ok {
			continue
		}
		edge, ok := v.blocks[blockKey{c.id, pod}]
		if !ok || !v.s.synced(kube.KindEndpointSlice) ||
			v.noReadyEndpoints(edge.service) {
			continue
		}
		return outcome{weight: CallTargetWeight,
			code:   rootcause.ProofCalleeReady,
			fields: []string{edge.service.Name},
			text:   "the Service of the blocked call has ready endpoints"}
	}
	return outcome{}
}

func init() {
	scorers = append(scorers, scorer{"port-not-served", scorePortNotServed},
		scorer{"callee-ready", scoreCalleeReady})
}
