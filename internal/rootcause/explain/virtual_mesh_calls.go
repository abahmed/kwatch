package explain

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A service mesh or CNI policy is stated only when its written rules
// deny the exact call a failure names, and the failure looks the way
// that product refuses: an Istio 403, a Linkerd 403 or refused
// connection, a Cilium drop (a timeout).

// ModeDeniesCall is a policy that denies the effect's call. A finer mode
// names the call and the product: "DeniesCall.orders:8080.istio".
const ModeDeniesCall detection.Mode = "DeniesCall"

// meshCallRows say that such a policy explains the pods, and the Ready
// workloads, whose calls it denies.
var meshCallRows = []Row{
	{
		Name: RuleMeshPolicyDeniesCall,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeDeniesCall}},
		Link: LinkDenies,
		Effect: Side{Kind: kube.KindPod, Modes: callerFailuresAnd(
			detection.ModeNotReady, detection.ModeProbe,
			detection.ModeProbeReadiness)},
		Prior: 0.8,
	},
	{
		Name: RuleMeshPolicyDeniesCall,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeDeniesCall}},
		Link:   LinkDenies,
		Effect: Side{Group: AnyGroup, Kind: AnyKind, Modes: loggedCalls},
		Prior:  0.8,
	},
}

// meshBlock is what one policy denies one pod.
type meshBlock struct {
	call     clusterCall
	product  string
	omission bool
	policies []inventory.EntityID
}

var (
	rbacDenied      = regexp.MustCompile(failtext.MeshRefuses)
	forbiddenDenied = regexp.MustCompile(`\b403 forbidden\b|` +
		`(?:\bhttp(?:/\d(?:\.\d)?)?|\bstatus(?:[ _]?code)?|` +
		`\bresponded with|\breturned|\bresponse(?: code)?)["']?` +
		`[ :=]{1,3}["']?403\b|code = permissiondenied|` +
		`\bpermission_denied\b`)
	refusedCall = regexp.MustCompile(failtext.Refused)
	droppedCall = regexp.MustCompile(failtext.Timeout)
)

// denialSigns are the ways the lower-cased text says a call was turned
// away.
func denialSigns(lower string) kube.DenialSign {
	var signs kube.DenialSign
	// Istio's words are not Linkerd's bare 403.
	if rbacDenied.MatchString(lower) {
		return kube.SignRBAC
	}
	if forbiddenDenied.MatchString(lower) {
		signs |= kube.SignForbidden
	}
	if refusedCall.MatchString(lower) {
		signs |= kube.SignRefused
	}
	if droppedCall.MatchString(lower) {
		signs |= kube.SignTimeout
	}
	return signs
}

// meshTexts are the words of a failing pod, or of a Ready workload's
// logged failure, with the pod that stands for them.
func (v *view) meshTexts(
	id inventory.EntityID,
) (inventory.EntityID, []string) {
	var texts []string
	if pod, ok := v.loggedCaller(id); ok {
		for _, f := range v.s.Findings[id] {
			if f.Mode == detection.ModeLogCallFailing {
				texts = append(texts, v.evidenceTexts(f)...)
			}
		}
		v.unitGate(pod)
		return pod, texts
	}
	if id.Kind != kube.KindPod || !v.unitGate(id) {
		return id, nil
	}
	for _, f := range v.unitFindingsIn(id, stalledFailures) {
		texts = append(texts, v.callTexts(f)...)
	}
	return id, texts
}

// meshCallHops lead from a failing caller to the policies that deny a
// call its own errors name.
func (v *view) meshCallHops(id inventory.EntityID) []hop {
	pod, texts := v.meshTexts(id)
	var out []hop
	seen := map[clusterCall]bool{}
	for _, text := range texts {
		lower := strings.ToLower(text)
		signs := denialSigns(lower)
		if signs == 0 || len(seen) >= maxCallEdges {
			continue
		}
		call, ok := v.mentionedService(lower, endpointDenied, "", pod)
		if !ok || seen[call] {
			continue
		}
		seen[call] = true
		out = append(out, v.denialHops(pod, call, signs)...)
	}
	return out
}

// denialHops asks each product about the call.
func (v *view) denialHops(
	pod inventory.EntityID, call clusterCall, signs kube.DenialSign,
) []hop {
	v.gate(pod, inventory.CoreID(kube.KindNamespace, "", pod.Namespace))
	v.gate(pod, inventory.CoreID(kube.KindNamespace, "",
		call.service.Namespace))
	var out []hop
	for _, engine := range kube.PolicyEngines() {
		if !v.allVerifiable(engine.Kinds()) {
			continue
		}
		got := kube.JudgeCall(v.s.Model, engine, pod, call.service,
			call.port)
		if got.Verdict != kube.VerdictDenied || got.Signs&signs == 0 {
			continue
		}
		for _, policy := range got.Policies {
			key := blockKey{policy, pod}
			if v.meshBlocks == nil {
				v.meshBlocks = map[blockKey]meshBlock{}
			}
			if _, known := v.meshBlocks[key]; !known {
				v.meshBlocks[key] = meshBlock{call, engine.Product(),
					got.ByOmission, got.Policies}
				out = append(out, hop{link: LinkDenies, to: policy})
			}
		}
	}
	return out
}

func (v *view) allVerifiable(kinds []inventory.Kind) bool {
	return !slices.ContainsFunc(kinds, func(k inventory.Kind) bool {
		return !v.s.verifiable(k)
	})
}

// meshModes is the pseudo mode of a policy that denies the effect's call.
// As for NetworkPolicies, one that always stood is not what broke it,
// unless the caller itself is new or changed.
func (v *view) meshModes(
	policy, effect inventory.EntityID, link LinkType,
) []modeHealth {
	pod, ok := v.unitOf(effect)
	if !ok {
		pod, ok = v.loggedCaller(effect)
	}
	block, denied := v.meshBlocks[blockKey{policy, pod}]
	if !ok || !denied || link != LinkDenies ||
		policy != v.decidingPolicy(block, pod, effect) {
		return nil
	}
	return pseudoFailing(ModeDeniesCall + detection.Mode("."+
		block.call.service.Name+callPort(blockedCall{port: block.call.port})+
		"."+block.product))
}

// changedAhead is when id last changed before effect began to fail: a
// later change is a fix attempt.
func (v *view) changedAhead(
	id, effect inventory.EntityID,
) (time.Time, bool) {
	cutoff := v.changeCutoff(id, effect, LinkDenies)
	var last time.Time
	for _, c := range v.changesOf(id) {
		if (!cutoff.ok || !c.At.After(cutoff.t)) && c.At.After(last) {
			last = c.At
		}
	}
	return last, !last.IsZero()
}

// decidingPolicy is the one policy of a denial that is stated: the one
// edited last before the failure or, when only the caller is new or
// changed, the first. Several policies that deny one call together are
// one problem with one root.
func (v *view) decidingPolicy(
	block meshBlock, pod, effect inventory.EntityID,
) inventory.EntityID {
	var best, first inventory.EntityID
	var latest time.Time
	for _, id := range block.policies {
		if v.onlyAdds(id, block) {
			continue
		}
		if first.IsZero() {
			first = id
		}
		if at, ok := v.changedAhead(id, effect); ok && at.After(latest) {
			best, latest = id, at
		}
	}
	if best.IsZero() {
		caller := rootcause.TopOwner(v.s.Model, pod)
		if _, ok := v.changedAhead(caller, effect); ok {
			return first
		}
	}
	return best
}

// onlyAdds reports a new policy that only adds allowed traffic beside one
// that already stood: it cannot have cut the call off.
func (v *view) onlyAdds(policy inventory.EntityID, block meshBlock) bool {
	// A Server is the restriction itself.
	return block.omission && policy.Kind != "server" &&
		v.onlyCreated(policy) &&
		slices.ContainsFunc(block.policies, func(o inventory.EntityID) bool {
			return o != policy && len(v.changesOf(o)) == 0
		})
}
