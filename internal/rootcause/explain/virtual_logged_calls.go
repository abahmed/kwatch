package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A workload whose pods stay Ready while its log keeps reporting calls
// that time out or are refused has no failing pod to walk from. Its
// replicas run one template, so one pod stands for them: the policies
// that block the calls that pod makes, and those that select it, are the
// candidates, as for a crashing pod.

var loggedCalls = []detection.Mode{detection.ModeLogCallFailing}

// loggedCallRows say that a policy that blocks a call, or that selects
// the caller and changed lately, explains a Ready workload whose log
// reports calls that failed to connect.
var loggedCallRows = []Row{
	{
		// A policy only drops packets: the log must say a call got no
		// answer, as for policy-restricts below.
		Name: RulePolicyBlocksCall,
		Cause: Side{Kind: kube.KindNetworkPolicy,
			Modes: []detection.Mode{ModeBlocksCall}},
		Link: LinkDenies,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: loggedCalls, Signal: SignalUnanswered},
		Prior: 0.8,
	},
	{
		// The same policy, when it is the cluster DNS it keeps away.
		Name: RulePolicyBlocksCall,
		Cause: Side{Kind: kube.KindNetworkPolicy,
			Modes: []detection.Mode{ModeBlocksDNS}},
		Link: LinkDenies,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: loggedCalls, Signal: SignalDNS},
		Prior: 0.8,
	},
	{
		// A changed policy only drops packets: the log must say a
		// call got no answer (see the policy-restricts row of
		// workloadRows).
		Name: "policy-restricts",
		Cause: Side{Kind: kube.KindNetworkPolicy,
			Modes: []detection.Mode{ModeChanged}},
		Link: LinkRestricts,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: loggedCalls, Signal: SignalUnanswered},
		Prior: 0.6,
	},
	{
		// The Service the log names has nothing to answer with, or the
		// workload behind it fails: the caller only reports it.
		Name: "called-service-no-endpoints",
		Cause: Side{Kind: kube.KindService,
			Modes: []detection.Mode{detection.ModeNoEndpoints}},
		Link: LinkCalls,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: loggedCalls},
		Prior: 0.6,
	},
	{
		Name: RuleCalledServiceBackendsFailing,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeBackendsFailing}},
		Link: LinkBacks,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: loggedCalls},
		Prior: 0.7,
	},
	{
		Name: RuleCalledServiceBackendChanged,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeBackendChanged}},
		Link: LinkBacks,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: loggedCalls},
		Prior: 0.65,
	},
	{
		// Only some of the pods have started since the edit.
		Name: RuleConfigMapMissingOrChanged,
		Cause: Side{Kind: kube.KindConfigMap,
			Modes: []detection.Mode{ModeLoadedByRestart}},
		Link: LinkUses,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: loggedCalls},
		Prior: 0.75,
	},
	{
		Name: RuleConfigMissingOrChanged,
		Cause: Side{Kind: kube.KindSecret,
			Modes: []detection.Mode{ModeLoadedByRestart}},
		Link: LinkUses,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: loggedCalls},
		Prior: 0.75,
	},
}

// loggedCaller is the pod that stands for a workload whose log reports
// failing calls.
func (v *view) loggedCaller(id inventory.EntityID) (inventory.EntityID, bool) {
	if !slices.Contains(kube.WorkloadKinds, id.Kind) ||
		!v.hasMode(id, loggedCalls) {
		return inventory.EntityID{}, false
	}
	pods := v.ownedPods(id)
	if len(pods) == 0 {
		return inventory.EntityID{}, false
	}
	sortIDs(pods)
	return pods[0], true
}

// loggedCallHops lead from such a workload to the policies that block
// its calls or select its pods, and to the Service its log names.
func (v *view) loggedCallHops(id inventory.EntityID) []hop {
	pod, ok := v.loggedCaller(id)
	if !ok {
		return nil
	}
	// The pod is Ready: only its containers gate the hop.
	v.unitGate(pod)
	out := append(v.blockHops(pod), v.policyHops(pod)...)
	if call, ok := v.clusterCallOf(id); ok {
		out = append(out, hop{link: LinkCalls, to: call.service})
		for _, owner := range v.backendOwners(call.service) {
			if owner != id {
				out = append(out, hop{link: LinkBacks, to: owner})
			}
		}
	}
	if call, ok := v.callOf(id); ok {
		out = append(out, v.outsideHops(id, call.endpoint)...)
	}
	return append(out, hopsTo(LinkUses, v.partlyLoadedConfigs(id)...)...)
}

// loggedCallOf is the call to an existing Service that the log of a
// Ready workload reports as failing.
func (v *view) loggedCallOf(id inventory.EntityID) (clusterCall, bool) {
	pod, ok := v.loggedCaller(id)
	if !ok {
		return clusterCall{}, false
	}
	for _, f := range v.s.Findings[id] {
		if f.Mode != detection.ModeLogCallFailing {
			continue
		}
		for _, text := range v.evidenceTexts(f) {
			if call, ok := v.serviceIn(text, pod); ok {
				return call, true
			}
		}
	}
	return clusterCall{}, false
}
