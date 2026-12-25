package kube

import (
	"encoding/json"
	"sort"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Istio AuthorizationPolicy, enforced by the destination's sidecar.
// Order (CUSTOM, then DENY, then ALLOW) and matching follow
// istio.io/latest/docs/reference/config/security/authorization-policy/.

// istioRootNamespace is the default meshConfig.rootNamespace: its
// policies apply to every namespace.
const istioRootNamespace = "istio-system"

const kindAuthorizationPolicy inventory.Kind = "authorizationpolicy"

type istioSpec struct {
	Selector   *istioSelector  `json:"selector"`
	Action     string          `json:"action"`
	Rules      []istioRule     `json:"rules"`
	Provider   json.RawMessage `json:"provider"`
	TargetRef  json.RawMessage `json:"targetRef"`
	TargetRefs json.RawMessage `json:"targetRefs"`
}

type istioSelector struct {
	MatchLabels map[string]string `json:"matchLabels"`
}

type istioPolicy struct {
	id   inventory.EntityID
	spec istioSpec
}

type istioEngine struct{}

// Product implements PolicyEngine.
func (istioEngine) Product() string { return "istio" }

// Kinds implements PolicyEngine.
func (istioEngine) Kinds() []inventory.Kind {
	return []inventory.Kind{kindAuthorizationPolicy, KindPod}
}

func (istioEngine) judge(r inventory.Reader, c policyCall) Judgement {
	// Only a sidecar enforces workload policies: without one (or with a
	// waypoint or ztunnel instead) kwatch cannot tell what applies.
	if !c.to.has(istioProxy) {
		return Judgement{Verdict: VerdictUnknown}
	}
	policies, readable := istioPolicies(r, c.to)
	if !readable {
		return Judgement{Verdict: VerdictUnknown}
	}
	var denies, allows []istioPolicy
	for _, p := range policies {
		switch p.spec.Action {
		case "DENY":
			denies = append(denies, p)
		case "", "ALLOW":
			allows = append(allows, p)
		case "AUDIT":
		default:
			// CUSTOM hands the call to a provider kwatch cannot ask.
			return Judgement{Verdict: VerdictUnknown}
		}
	}
	return istioDecide(c, denies, allows)
}

func istioDecide(c policyCall, denies, allows []istioPolicy) Judgement {
	denied := Judgement{Verdict: VerdictDenied, Signs: SignRBAC}
	unsure := false
	for _, p := range denies {
		switch istioMatches(p.spec, c) {
		case triYes:
			denied.Policies = append(denied.Policies, p.id)
		case triUnknown:
			unsure = true
		}
	}
	if len(denied.Policies) > 0 {
		return denied
	}
	if unsure {
		return Judgement{Verdict: VerdictUnknown}
	}
	allowed := triNo
	for _, p := range allows {
		allowed = orTri(allowed, istioMatches(p.spec, c))
		denied.Policies = append(denied.Policies, p.id)
	}
	switch {
	case len(allows) == 0 || allowed == triYes:
		return Judgement{Verdict: VerdictAllowed}
	case allowed == triUnknown:
		return Judgement{Verdict: VerdictUnknown}
	}
	denied.ByOmission = true
	return denied
}

// istioPolicies are the sidecar policies that select the destination.
// A policy with targetRefs binds to a waypoint or gateway, not to a
// sidecar.
func istioPolicies(
	r inventory.Reader, to meshPod,
) (out []istioPolicy, readable bool) {
	namespaces := []string{to.id.Namespace}
	if to.id.Namespace != istioRootNamespace {
		namespaces = append(namespaces, istioRootNamespace)
	}
	for _, ns := range namespaces {
		for _, e := range policiesOf(r, istioGroup,
			kindAuthorizationPolicy, ns) {
			var doc struct {
				Spec istioSpec `json:"spec"`
			}
			enforced, ok := readSpec(e, &doc)
			if !ok {
				return nil, false
			}
			if enforced && len(doc.Spec.TargetRef) == 0 &&
				len(doc.Spec.TargetRefs) == 0 &&
				istioSelects(doc.Spec.Selector, to) {
				out = append(out, istioPolicy{id: e.ID, spec: doc.Spec})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].id.String() < out[j].id.String()
	})
	return out, len(out) <= maxPoliciesPerPod
}

func istioSelects(s *istioSelector, to meshPod) bool {
	if s == nil {
		return true
	}
	for k, v := range s.MatchLabels {
		if to.labels[k] != v {
			return false
		}
	}
	return true
}
