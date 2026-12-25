package explain

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// LinkDenies links a NetworkPolicy, as the cause, to the pod whose call
// it stops.
const LinkDenies LinkType = "denies"

// ModeBlocksCall is a policy that stops the effect's call to a Service.
// A finer mode names the call: "BlocksCall.postgres:5432".
const ModeBlocksCall detection.Mode = "BlocksCall"

// ModeBlocksDNS is ModeBlocksCall for the usual name of the cluster DNS.
const ModeBlocksDNS = ModeBlocksCall + ".kube-dns:53"

// ingressMark follows the call in the mode of a policy whose ingress
// rules leave the caller out; the peers it admits come after it:
// "BlocksCall.postgres:5432.ingress.pods app=admin".
const ingressMark = ".ingress."

// maxCallEdges bounds the dependencies checked for one failing pod.
const maxCallEdges = 8

// policyCallRows say that a policy created or changed recently, which
// stops a call its pod makes, explains the pod's failure.
var policyCallRows = []Row{{
	Name: RulePolicyBlocksCall,
	Cause: Side{Kind: kube.KindNetworkPolicy,
		Modes: []detection.Mode{ModeBlocksCall}},
	Link: LinkDenies,
	Effect: Side{Kind: kube.KindPod, Modes: callerFailuresAnd(
		detection.ModeNotReady, detection.ModeProbe)},
	Prior: 0.8,
}}

// blockedCall is a dependency edge a policy stops.
type blockedCall struct {
	service inventory.EntityID
	port    int
	// peers names who the blocking policy admits ingress from, when the
	// callee's ingress blocks the call and every rule names its peers.
	peers string
}

// blockKey is one policy blocking one pod.
type blockKey struct{ policy, pod inventory.EntityID }

// noDNSAnswer is a lookup that got no answer, or that does not say what
// it got.
var noDNSAnswer = regexp.MustCompile(failtext.NoAnswer + `|` +
	failtext.LookupFailed)

// dnsEdges are the cluster DNS Services, when the pod's own lookups may
// not reach them.
func (v *view) dnsEdges(pod inventory.EntityID) []blockedCall {
	asks := func(line string) bool {
		return noDNSAnswer.MatchString(strings.ToLower(line))
	}
	if !slices.ContainsFunc(v.callerLines(pod), asks) {
		return nil
	}
	var out []blockedCall
	for _, service := range kube.DNSServices(v.s.Model) {
		out = append(out, blockedCall{service: service, port: dnsPort})
	}
	return out
}

// dnsPort is where cluster DNS answers.
const dnsPort = 53

// callEdges are the Services the pod calls: the one its error names, the
// cluster DNS its lookups fail at, then the ones its configuration names
// that exist.
func (v *view) callEdges(pod inventory.EntityID) []blockedCall {
	var out []blockedCall
	if call, ok := v.clusterCallOf(pod); ok {
		out = append(out, blockedCall{service: call.service, port: call.port})
	}
	out = append(out, v.dnsEdges(pod)...)
	if entity, ok := v.s.Model.Entity(pod); ok {
		for _, ref := range kube.ServiceCalls(entity) {
			if v.s.Model.Exists(ref.Service) {
				out = append(out, blockedCall{service: ref.Service, port: ref.Port})
			}
		}
	}
	if len(out) > maxCallEdges {
		out = out[:maxCallEdges]
	}
	return out
}

// policyCallHops lead from a failing pod to the policies that stop one
// of its calls. The namespaces gate the hop: a policy created later
// marks its namespace as moved.
func (v *view) policyCallHops(pod inventory.EntityID) []hop {
	if !v.unitGate(pod) {
		return nil
	}
	return v.blockHops(pod)
}

// blockHops are the policies that stop a call the pod makes.
func (v *view) blockHops(pod inventory.EntityID) []hop {
	if v.blocks == nil {
		v.blocks = map[blockKey]blockedCall{}
		v.relabeled = map[inventory.EntityID]blockedCall{}
	}
	var out []hop
	for _, edge := range v.callEdges(pod) {
		v.gate(pod, inventory.CoreID(kube.KindNamespace, "", pod.Namespace))
		v.gate(pod, inventory.CoreID(kube.KindNamespace, "",
			edge.service.Namespace))
		block, blocked := kube.CallBlocked(v.s.Model, pod, edge.service,
			edge.port)
		if !blocked {
			continue
		}
		if owner, ok := v.lostLabels(pod, edge); ok {
			// The policies let its release before through.
			v.relabeled[pod] = edge
			out = append(out, hop{link: LinkDenies, to: owner})
			continue
		}
		for _, policy := range block.Policies {
			key := blockKey{policy, pod}
			if _, seen := v.blocks[key]; !seen {
				if !block.Egress {
					edge.peers = kube.IngressPeers(v.s.Model, policy)
				}
				v.blocks[key] = edge
				out = append(out, hop{link: LinkDenies, to: policy})
			}
		}
	}
	return out
}

// blockModes is the pseudo mode of a policy that blocks the effect's
// call and changed inside the causal window: a policy that has always
// been there is not what broke it.
func (v *view) blockModes(
	policy, effect inventory.EntityID, link LinkType,
) []modeHealth {
	pod, ok := v.unitOf(effect)
	if !ok {
		pod, ok = v.loggedCaller(effect)
	}
	if !ok || link != LinkDenies || len(v.changesOf(policy)) == 0 {
		return nil
	}
	edge, ok := v.blocks[blockKey{policy, pod}]
	if !ok {
		return nil
	}
	mode := ModeBlocksCall +
		detection.Mode("."+edge.service.Name+callPort(edge))
	if edge.peers != "" {
		mode += detection.Mode(ingressMark + edge.peers)
	}
	return pseudoFailing(mode)
}

func callPort(edge blockedCall) string {
	if edge.port == 0 {
		return ""
	}
	return ":" + strconv.Itoa(edge.port)
}
