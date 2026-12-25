package kube

import (
	"encoding/json"
	"net"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

type linkerdRef struct {
	Group     string `json:"group"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
}

type linkerdAuthzPolicy struct {
	TargetRef linkerdRef   `json:"targetRef"`
	Required  []linkerdRef `json:"requiredAuthenticationRefs"`
}

type linkerdNetwork struct {
	CIDR   string   `json:"cidr"`
	Except []string `json:"except"`
}

type linkerdServerAuthz struct {
	Server struct {
		Name     string          `json:"name"`
		Selector json.RawMessage `json:"selector"`
	} `json:"server"`
	Client struct {
		Unauthenticated bool             `json:"unauthenticated"`
		Networks        []linkerdNetwork `json:"networks"`
		MeshTLS         *struct {
			Identities      []string     `json:"identities"`
			ServiceAccounts []linkerdRef `json:"serviceAccounts"`
			Unauthenticated bool         `json:"unauthenticatedTLS"`
		} `json:"meshTLS"`
	} `json:"client"`
}

// linkerdAuthorized is whether any authorization of the Server lets the
// caller through, with the policies that were weighed.
func linkerdAuthorized(
	r inventory.Reader, c policyCall, server inventory.Entity,
) (tri, []inventory.EntityID) {
	ns := server.ID.Namespace
	out := triNo
	var weighed []inventory.EntityID
	for _, e := range policiesOf(r, linkerdGroup,
		kindAuthorizationPolicy, ns) {
		verdict, targets := linkerdPolicyAllows(r, c, e, server.ID)
		if targets {
			out, weighed = orTri(out, verdict), append(weighed, e.ID)
		}
	}
	for _, e := range policiesOf(r, linkerdGroup, kindServerAuthz, ns) {
		verdict, targets := linkerdServerAuthzAllows(c, e, server.ID)
		if targets {
			out, weighed = orTri(out, verdict), append(weighed, e.ID)
		}
	}
	return out, weighed
}

// linkerdPolicyAllows judges one AuthorizationPolicy. It applies to the
// Server it targets and, targeting its namespace, to every Server there;
// all its authentications must hold. A route target is not judged.
func linkerdPolicyAllows(
	r inventory.Reader, c policyCall, e inventory.Entity,
	server inventory.EntityID,
) (tri, bool) {
	var doc struct {
		Spec linkerdAuthzPolicy `json:"spec"`
	}
	if _, ok := readSpec(e, &doc); !ok {
		return triUnknown, true
	}
	target := doc.Spec.TargetRef
	switch target.Kind {
	case "Server":
		if target.Name != server.Name {
			return triNo, false
		}
	case kindNamespaceRef:
	default:
		return triUnknown, true
	}
	if len(doc.Spec.Required) == 0 {
		return triUnknown, true
	}
	out := triYes
	for _, ref := range doc.Spec.Required {
		out = andTri(out, linkerdAuthn(r, c.from, ref, e.ID.Namespace))
	}
	return out, true
}

func linkerdAuthn(
	r inventory.Reader, from meshPod, ref linkerdRef, namespace string,
) tri {
	if ref.Namespace != "" {
		namespace = ref.Namespace
	}
	switch ref.Kind {
	case kindServiceAccount:
		return triOf(from.has(linkerdProxy) && ref.Name == from.account &&
			namespace == from.id.Namespace)
	case "MeshTLSAuthentication":
		return linkerdMeshTLS(r, from,
			inventory.NewEntityID(linkerdGroup, kindMeshTLSAuthn,
				namespace, ref.Name))
	case "NetworkAuthentication":
		return linkerdNetworkAuthn(r, from,
			inventory.NewEntityID(linkerdGroup, kindNetworkAuthn,
				namespace, ref.Name))
	}
	return triUnknown
}

func linkerdMeshTLS(
	r inventory.Reader, from meshPod, id inventory.EntityID,
) tri {
	var doc struct {
		Spec struct {
			Identities []string     `json:"identities"`
			Refs       []linkerdRef `json:"identityRefs"`
		} `json:"spec"`
	}
	e, found := r.Entity(id)
	if !found {
		return triUnknown
	}
	if _, ok := readSpec(e, &doc); !ok {
		return triUnknown
	}
	out := linkerdIdentity(doc.Spec.Identities, from)
	for _, ref := range doc.Spec.Refs {
		ns := ref.Namespace
		if ns == "" {
			ns = id.Namespace
		}
		switch ref.Kind {
		case kindServiceAccount:
			out = orTri(out, triOf(from.has(linkerdProxy) &&
				ref.Name == from.account && ns == from.id.Namespace))
		case kindNamespaceRef:
			out = orTri(out, triOf(from.has(linkerdProxy) &&
				ref.Name == from.id.Namespace))
		default:
			out = orTri(out, triUnknown)
		}
	}
	return out
}

// linkerdIdentity matches identity strings
// "<sa>.<ns>.serviceaccount.identity.linkerd.cluster.local", where "*"
// is every meshed client and "*." a whole suffix. The trust domain of
// this cluster is not known, so a match that differs only there is
// unknown.
func linkerdIdentity(patterns []string, from meshPod) tri {
	if len(patterns) == 0 || !from.has(linkerdProxy) {
		return triNo
	}
	head := from.account + "." + from.id.Namespace +
		".serviceaccount.identity."
	full := head + "linkerd.cluster.local"
	out := triNo
	for _, p := range patterns {
		suffix, wild := strings.CutPrefix(p, "*")
		switch {
		case p == "*" || p == full || wild && strings.HasSuffix(full, suffix):
			return triYes
		case strings.HasPrefix(p, head) || wild && strings.HasPrefix(suffix,
			"."+from.id.Namespace+".serviceaccount.identity."):
			out = triUnknown
		}
	}
	return out
}

func linkerdNetworkAuthn(
	r inventory.Reader, from meshPod, id inventory.EntityID,
) tri {
	var doc struct {
		Spec struct {
			Networks []linkerdNetwork `json:"networks"`
		} `json:"spec"`
	}
	e, found := r.Entity(id)
	if !found {
		return triUnknown
	}
	if _, ok := readSpec(e, &doc); !ok {
		return triUnknown
	}
	return inNetworks(doc.Spec.Networks, from.ip)
}

func inNetworks(networks []linkerdNetwork, ip net.IP) tri {
	out := triNo
	for _, n := range networks {
		in := inBlocks([]string{n.CIDR}, ip)
		if len(n.Except) > 0 {
			in = andTri(in, inBlocks(n.Except, ip).not())
		}
		out = orTri(out, in)
	}
	return out
}

func linkerdServerAuthzAllows(
	c policyCall, e inventory.Entity, server inventory.EntityID,
) (tri, bool) {
	var doc struct {
		Spec linkerdServerAuthz `json:"spec"`
	}
	if _, ok := readSpec(e, &doc); !ok {
		return triUnknown, true
	}
	s := doc.Spec
	if len(s.Server.Selector) > 0 {
		return triUnknown, true
	}
	if s.Server.Name != server.Name {
		return triNo, false
	}
	out := linkerdClient(s, c.from)
	if len(s.Client.Networks) > 0 {
		out = andTri(out, inNetworks(s.Client.Networks, c.from.ip))
	}
	return out, true
}

func linkerdClient(s linkerdServerAuthz, from meshPod) tri {
	if s.Client.Unauthenticated {
		return triYes
	}
	tls := s.Client.MeshTLS
	if tls == nil {
		return triUnknown
	}
	if tls.Unauthenticated {
		return triOf(from.has(linkerdProxy))
	}
	named := slices.ContainsFunc(tls.ServiceAccounts, func(r linkerdRef) bool {
		ns := r.Namespace
		if ns == "" {
			ns = from.id.Namespace
		}
		return from.has(linkerdProxy) && r.Name == from.account &&
			ns == from.id.Namespace
	})
	return orTri(triOf(named), linkerdIdentity(tls.Identities, from))
}
