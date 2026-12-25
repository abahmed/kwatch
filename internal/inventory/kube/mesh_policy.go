package kube

import (
	"github.com/abahmed/kwatch/internal/inventory"
)

// Service meshes and CNIs have policies of their own. Each product has
// an engine that judges one call against the written rules; a rule that
// depends on anything kwatch cannot know answers Unknown, and only Denied
// is ever stated.

// tri is a three-valued answer to "does this match": and is the minimum,
// or the maximum, not the mirror.
type tri int8

const (
	triNo tri = iota
	triUnknown
	triYes
)

func triOf(b bool) tri {
	if b {
		return triYes
	}
	return triNo
}

func (t tri) not() tri { return triYes - t }

func andTri(values ...tri) tri {
	out := triYes
	for _, v := range values {
		out = min(out, v)
	}
	return out
}

func orTri(values ...tri) tri {
	out := triNo
	for _, v := range values {
		out = max(out, v)
	}
	return out
}

// Verdict is what the policies of one product say about a call.
type Verdict int8

// Verdicts.
const (
	VerdictAllowed Verdict = iota
	VerdictUnknown
	VerdictDenied
)

// DenialSign is how a caller sees a denial: the failures a policy of
// the product can explain.
type DenialSign uint8

// Denial signs.
const (
	// SignRBAC is Istio's HTTP 403 "RBAC: access denied".
	SignRBAC DenialSign = 1 << iota
	// SignForbidden is Linkerd's HTTP 403 or gRPC PermissionDenied.
	SignForbidden
	// SignRefused is Linkerd refusing a connection it knows is not HTTP.
	SignRefused
	// SignTimeout is a packet dropped by the network (Cilium L3/L4).
	SignTimeout
)

// Judgement is one engine's answer about a call.
type Judgement struct {
	Verdict Verdict
	// Policies are the objects whose rules deny the call.
	Policies []inventory.EntityID
	// ByOmission is set when no rule allows the call, rather than one
	// denying it: a policy that only added allowed traffic cannot be why.
	ByOmission bool
	// Egress is true when the caller's side denies.
	Egress bool
	Signs  DenialSign
}

// policyCall is one caller, one backend pod and one target port.
type policyCall struct {
	from, to meshPod
	port     int
	proto    string
}

// PolicyEngine judges calls against one product's policies.
type PolicyEngine interface {
	// Product names the mesh or CNI.
	Product() string
	// Kinds are every kind the engine reads: with one out of sight it
	// cannot know whether something allows the call.
	Kinds() []inventory.Kind
	judge(r inventory.Reader, call policyCall) Judgement
}

// PolicyEngines are the products kwatch judges.
func PolicyEngines() []PolicyEngine {
	return []PolicyEngine{istioEngine{}, linkerdEngine{}, ciliumEngine{}}
}

// JudgeCall asks engine whether it denies pod caller's call to service
// on port (0 when unknown, which checks every port). The call is denied
// only when it is denied to every backend pod on every target; anything
// else is Unknown or Allowed.
func JudgeCall(
	r inventory.Reader, engine PolicyEngine,
	caller, service inventory.EntityID, port int,
) Judgement {
	from, ok := meshPodOf(r, caller)
	backends := backendPods(r, service)
	if !ok || len(backends) == 0 {
		return Judgement{Verdict: VerdictUnknown}
	}
	var first Judgement
	for i, backend := range backends {
		to, _ := meshPodOf(r, backend.id)
		for j, t := range serviceTargets(r, service, port) {
			got := engine.judge(r,
				policyCall{from: from, to: to, port: t.port, proto: t.proto})
			if got.Verdict != VerdictDenied {
				return got
			}
			if i == 0 && j == 0 {
				first = got
			}
		}
	}
	return first
}
