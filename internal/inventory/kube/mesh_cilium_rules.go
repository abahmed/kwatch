package kube

import (
	"encoding/json"
	"strconv"
	"strings"
)

// ciliumPeers is one ingress, egress or deny rule.
type ciliumPeers struct {
	FromEndpoints []ciliumSelector `json:"fromEndpoints"`
	ToEndpoints   []ciliumSelector `json:"toEndpoints"`
	FromEntities  []string         `json:"fromEntities"`
	ToEntities    []string         `json:"toEntities"`
	// Addresses never match a pod Cilium manages.
	FromCIDR    []json.RawMessage `json:"fromCIDR"`
	ToCIDR      []json.RawMessage `json:"toCIDR"`
	FromCIDRSet []json.RawMessage `json:"fromCIDRSet"`
	ToCIDRSet   []json.RawMessage `json:"toCIDRSet"`
	// None of these is judged.
	FromNodes      json.RawMessage   `json:"fromNodes"`
	ToNodes        json.RawMessage   `json:"toNodes"`
	FromGroups     json.RawMessage   `json:"fromGroups"`
	ToGroups       json.RawMessage   `json:"toGroups"`
	ToServices     json.RawMessage   `json:"toServices"`
	ToFQDNs        json.RawMessage   `json:"toFQDNs"`
	Authentication json.RawMessage   `json:"authentication"`
	FromRequires   []json.RawMessage `json:"fromRequires"`
	ToRequires     []json.RawMessage `json:"toRequires"`
	ICMPs          json.RawMessage   `json:"icmps"`
	ToPorts        []struct {
		Ports []struct {
			Port     string `json:"port"`
			Protocol string `json:"protocol"`
			EndPort  int    `json:"endPort"`
		} `json:"ports"`
		// L7 rules refuse with a 403, not a drop.
		Rules          json.RawMessage `json:"rules"`
		ServerNames    json.RawMessage `json:"serverNames"`
		TerminatingTLS json.RawMessage `json:"terminatingTLS"`
		OriginatingTLS json.RawMessage `json:"originatingTLS"`
		Listener       json.RawMessage `json:"listener"`
	} `json:"toPorts"`
}

// matches is whether any of the rules of a matches the other pod on the
// call's port.
func (a ciliumAttached) matches(
	rules []ciliumPeers, other meshPod, c policyCall, egress bool,
) tri {
	out := triNo
	for _, rule := range rules {
		out = orTri(out, andTri(rule.peers(other, a.namespace, egress),
			rule.ports(c)))
	}
	return out
}

// peers judges who the rule names. A rule that names only ports names
// every peer; an empty rule names none.
func (p ciliumPeers) peers(other meshPod, namespace string, egress bool) tri {
	selectors, entities := p.FromEndpoints, p.FromEntities
	cidrs := p.FromCIDR != nil || p.FromCIDRSet != nil
	unread := []json.RawMessage{p.FromNodes, p.FromGroups}
	if egress {
		selectors, entities = p.ToEndpoints, p.ToEntities
		cidrs = p.ToCIDR != nil || p.ToCIDRSet != nil
		unread = []json.RawMessage{p.ToNodes, p.ToGroups, p.ToServices,
			p.ToFQDNs}
	}
	out, named := triNo, selectors != nil || entities != nil || cidrs
	for _, raw := range unread {
		if len(raw) > 0 {
			out, named = triUnknown, true
		}
	}
	for _, s := range selectors {
		out = orTri(out, s.matches(other, namespace))
	}
	for _, entity := range entities {
		out = orTri(out, ciliumEntity(entity))
	}
	if !named {
		out = triOf(len(p.ToPorts) > 0)
	}
	// Authentication narrows the peers by what kwatch cannot see.
	if len(p.Authentication) > 0 {
		out = andTri(out, triUnknown)
	}
	return out
}

// ciliumEntity is whether the entity includes an ordinary pod.
func ciliumEntity(name string) tri {
	switch name {
	case "all", "cluster":
		return triYes
	case "world", "world-ipv4", "world-ipv6", "host", "remote-node",
		"kube-apiserver", "ingress", "health", "init", "unmanaged", "none":
		return triNo
	}
	return triUnknown
}

// ports judges the rule's L4 restriction.
func (p ciliumPeers) ports(c policyCall) tri {
	if len(p.ToPorts) == 0 {
		return triOf(len(p.ICMPs) == 0)
	}
	out := triNo
	for _, block := range p.ToPorts {
		match := triNo
		if len(block.Ports) == 0 {
			match = triUnknown
		}
		for _, port := range block.Ports {
			match = orTri(match, ciliumPort(
				port.Port, port.Protocol, port.EndPort, c))
		}
		if len(block.ServerNames)+len(block.TerminatingTLS)+
			len(block.OriginatingTLS)+len(block.Listener) > 0 {
			match = andTri(match, triUnknown)
		}
		out = orTri(out, match)
	}
	return out
}

func ciliumPort(text, proto string, end int, c policyCall) tri {
	if proto != "" && !strings.EqualFold(proto, "ANY") &&
		!strings.EqualFold(proto, c.proto) {
		return triNo
	}
	port, err := strconv.Atoi(text)
	switch {
	case err != nil || port == 0 || c.port == 0:
		return triUnknown
	case end > port:
		return triOf(c.port >= port && c.port <= end)
	}
	return triOf(c.port == port)
}
