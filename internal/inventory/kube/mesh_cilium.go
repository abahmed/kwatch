package kube

import (
	"encoding/json"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Cilium network policies, enforced on both ends of a connection, as in
// docs.cilium.io/en/stable/security/policy/: a rule section puts the
// selected pod in default deny for that direction, allow rules add up
// (with NetworkPolicies), and deny rules win over every allow. A drop is
// silent: the caller sees a timeout.

const (
	kindCiliumPolicy  inventory.Kind = "ciliumnetworkpolicy"
	kindCiliumCluster inventory.Kind = "ciliumclusterwidenetworkpolicy"
)

type ciliumDoc struct {
	Spec  *ciliumRule  `json:"spec"`
	Specs []ciliumRule `json:"specs"`
}

type ciliumRule struct {
	Endpoint    *ciliumSelector `json:"endpointSelector"`
	Node        *ciliumSelector `json:"nodeSelector"`
	Ingress     []ciliumPeers   `json:"ingress"`
	IngressDeny []ciliumPeers   `json:"ingressDeny"`
	Egress      []ciliumPeers   `json:"egress"`
	EgressDeny  []ciliumPeers   `json:"egressDeny"`
	DefaultDeny *struct {
		Ingress *bool `json:"ingress"`
		Egress  *bool `json:"egress"`
	} `json:"enableDefaultDeny"`
	Labels      json.RawMessage `json:"labels"`
	Description json.RawMessage `json:"description"`
	Log         json.RawMessage `json:"log"`
}

// ciliumAttached is one rule that selects the pod, with its object.
type ciliumAttached struct {
	id        inventory.EntityID
	namespace string
	rule      ciliumRule
}

type ciliumEngine struct{}

// Product implements PolicyEngine.
func (ciliumEngine) Product() string { return "cilium" }

// Kinds implements PolicyEngine.
func (ciliumEngine) Kinds() []inventory.Kind {
	return []inventory.Kind{kindCiliumPolicy, kindCiliumCluster,
		KindNetworkPolicy, KindPod}
}

func (ciliumEngine) judge(r inventory.Reader, c policyCall) Judgement {
	if c.from.hostNet || c.to.hostNet {
		return Judgement{Verdict: VerdictUnknown}
	}
	out := ciliumSide(r, c.from, c.to, c, true)
	if out.Verdict == VerdictDenied {
		return out
	}
	in := ciliumSide(r, c.to, c.from, c, false)
	if in.Verdict == VerdictAllowed {
		return out
	}
	return in
}

// ciliumSide judges one direction: pod's policies against the other pod.
func ciliumSide(
	r inventory.Reader, pod, other meshPod, c policyCall, egress bool,
) Judgement {
	unknown := Judgement{Verdict: VerdictUnknown}
	rules, readable := ciliumRules(r, pod)
	if !readable {
		return unknown
	}
	denied := Judgement{Verdict: VerdictDenied, Egress: egress,
		Signs: SignTimeout}
	unsure := false
	for _, a := range rules {
		_, deny := a.rule.sections(egress)
		switch a.matches(deny, other, c, egress) {
		case triYes:
			denied.Policies = appendOnce(denied.Policies, a.id)
		case triUnknown:
			unsure = true
		}
	}
	if len(denied.Policies) > 0 {
		return denied
	}
	allow, restricted := ciliumAllow(rules, other, c, egress)
	switch {
	case unsure:
		return unknown
	case len(restricted) == 0 || allow == triYes ||
		networkPolicyAllows(r, pod, other, c, egress):
		return Judgement{Verdict: VerdictAllowed}
	case allow == triUnknown:
		return unknown
	}
	denied.Policies, denied.ByOmission = restricted, true
	return denied
}

// ciliumAllow is whether any allow rule lets the call through, and the
// policies that put the pod in default deny for the direction.
func ciliumAllow(
	rules []ciliumAttached, other meshPod, c policyCall, egress bool,
) (tri, []inventory.EntityID) {
	allow := triNo
	var restricted []inventory.EntityID
	for _, a := range rules {
		rule, deny := a.rule.sections(egress)
		allow = orTri(allow, a.matches(rule, other, c, egress))
		if len(rule)+len(deny) > 0 && a.rule.defaultDenies(egress) {
			restricted = appendOnce(restricted, a.id)
		}
	}
	return allow, restricted
}

func appendOnce(
	ids []inventory.EntityID, id inventory.EntityID,
) []inventory.EntityID {
	if len(ids) > 0 && ids[len(ids)-1] == id {
		return ids
	}
	return append(ids, id)
}

func (r ciliumRule) sections(egress bool) (allow, deny []ciliumPeers) {
	if egress {
		return r.Egress, r.EgressDeny
	}
	return r.Ingress, r.IngressDeny
}

func (r ciliumRule) defaultDenies(egress bool) bool {
	if r.DefaultDeny == nil {
		return true
	}
	set := r.DefaultDeny.Ingress
	if egress {
		set = r.DefaultDeny.Egress
	}
	return set == nil || *set
}

// ciliumRules are the rules that select pod, sorted by object. It is not
// readable when a policy cannot be read, a selector cannot be judged or a
// rule carries requirements that bind every other rule.
func ciliumRules(
	r inventory.Reader, pod meshPod,
) (out []ciliumAttached, readable bool) {
	sources := []struct {
		kind      inventory.Kind
		namespace string
	}{{kindCiliumPolicy, pod.id.Namespace}, {kindCiliumCluster, ""}}
	for _, src := range sources {
		for _, e := range policiesOf(r, ciliumGroup, src.kind,
			src.namespace) {
			attached, ok := ciliumSelected(e, src.namespace, pod)
			if !ok {
				return nil, false
			}
			out = append(out, attached...)
		}
	}
	return out, !hasRequires(out) && len(out) <= maxPoliciesPerPod
}

// ciliumSelected are the rules of one object that select pod. A host
// policy (nodeSelector) selects none.
func ciliumSelected(
	e inventory.Entity, namespace string, pod meshPod,
) (out []ciliumAttached, readable bool) {
	var doc ciliumDoc
	enforced, ok := readSpec(e, &doc)
	if !ok || !enforced {
		return nil, ok
	}
	if doc.Spec != nil {
		doc.Specs = append(doc.Specs, *doc.Spec)
	}
	for _, rule := range doc.Specs {
		if rule.Node != nil {
			continue
		}
		switch rule.Endpoint.matches(pod, "") {
		case triUnknown:
			return nil, false
		case triYes:
			out = append(out, ciliumAttached{e.ID, namespace, rule})
		}
	}
	return out, true
}

func hasRequires(rules []ciliumAttached) bool {
	for _, a := range rules {
		for _, list := range [][]ciliumPeers{a.rule.Ingress,
			a.rule.IngressDeny, a.rule.Egress, a.rule.EgressDeny} {
			for _, p := range list {
				if len(p.FromRequires)+len(p.ToRequires) > 0 {
					return true
				}
			}
		}
	}
	return false
}

// networkPolicyAllows reports a NetworkPolicy that selects pod for the
// direction and admits the call: Cilium adds its allowances to its own.
func networkPolicyAllows(
	r inventory.Reader, pod, other meshPod, c policyCall, egress bool,
) bool {
	t := target{port: c.port, proto: c.proto}
	for _, p := range policiesSelecting(r, pod.podFacts, egress) {
		rules := p.rules.In
		if egress {
			rules = p.rules.Out
		}
		for _, rule := range rules {
			if ruleAllows(rule, p.id.Namespace, other.podFacts, t) {
				return true
			}
		}
	}
	return false
}

// ciliumAllows reports a Cilium policy that may admit what a
// NetworkPolicy does not: kwatch then cannot show the call is blocked.
func ciliumAllows(
	r inventory.Reader, pod, other podFacts, t target, egress bool,
) bool {
	full, ok := meshPodOf(r, pod.id)
	peer, ok2 := meshPodOf(r, other.id)
	if !ok || !ok2 {
		return false
	}
	rules, readable := ciliumRules(r, full)
	if !readable {
		return true
	}
	c := policyCall{port: t.port, proto: t.proto}
	allow, _ := ciliumAllow(rules, peer, c, egress)
	return allow != triNo
}
