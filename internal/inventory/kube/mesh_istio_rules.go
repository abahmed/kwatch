package kube

import (
	"encoding/json"
	"net"
	"strconv"
	"strings"
)

type istioRule struct {
	From []struct {
		Source istioSource `json:"source"`
	} `json:"from"`
	To []struct {
		Operation istioOperation `json:"operation"`
	} `json:"to"`
	When json.RawMessage `json:"when"`
}

type istioSource struct {
	Principals           []string        `json:"principals"`
	NotPrincipals        []string        `json:"notPrincipals"`
	Namespaces           []string        `json:"namespaces"`
	NotNamespaces        []string        `json:"notNamespaces"`
	ServiceAccounts      []string        `json:"serviceAccounts"`
	NotServiceAccounts   []string        `json:"notServiceAccounts"`
	IPBlocks             []string        `json:"ipBlocks"`
	NotIPBlocks          []string        `json:"notIpBlocks"`
	RequestPrincipals    json.RawMessage `json:"requestPrincipals"`
	NotRequestPrincipals json.RawMessage `json:"notRequestPrincipals"`
	RemoteIPBlocks       json.RawMessage `json:"remoteIpBlocks"`
	NotRemoteIPBlocks    json.RawMessage `json:"notRemoteIpBlocks"`
}

// HTTP matches (methods, paths, hosts) are never judged.
type istioOperation struct {
	Ports      []string        `json:"ports"`
	NotPorts   []string        `json:"notPorts"`
	Methods    json.RawMessage `json:"methods"`
	NotMethods json.RawMessage `json:"notMethods"`
	Paths      json.RawMessage `json:"paths"`
	NotPaths   json.RawMessage `json:"notPaths"`
	Hosts      json.RawMessage `json:"hosts"`
	NotHosts   json.RawMessage `json:"notHosts"`
}

// istioMatches is whether any rule of the policy matches the call. No
// rules never match; an empty rule always does.
func istioMatches(spec istioSpec, c policyCall) tri {
	out := triNo
	for _, rule := range spec.Rules {
		out = orTri(out, istioRuleMatches(rule, c))
	}
	return out
}

// A rule matches when one source, one operation and all conditions do;
// an unset from, to or when restricts nothing.
func istioRuleMatches(rule istioRule, c policyCall) tri {
	from := triYes
	if rule.From != nil {
		from = triNo
		for _, f := range rule.From {
			from = orTri(from, istioSourceMatches(f.Source, c.from))
		}
	}
	to := triYes
	if rule.To != nil {
		to = triNo
		for _, t := range rule.To {
			to = orTri(to, istioOperationMatches(t.Operation, c.port))
		}
	}
	when := triYes
	if len(rule.When) > 0 {
		when = triUnknown
	}
	return andTri(from, to, when)
}

func istioOperationMatches(o istioOperation, port int) tri {
	out := triYes
	for _, unread := range []json.RawMessage{o.Methods, o.NotMethods,
		o.Paths, o.NotPaths, o.Hosts, o.NotHosts} {
		if len(unread) > 0 {
			out = triUnknown
		}
	}
	if o.Ports != nil {
		out = andTri(out, portIn(o.Ports, port))
	}
	if o.NotPorts != nil {
		out = andTri(out, portIn(o.NotPorts, port).not())
	}
	return out
}

func portIn(list []string, port int) tri {
	if port == 0 {
		return triUnknown
	}
	for _, text := range list {
		if text == strconv.Itoa(port) {
			return triYes
		}
	}
	return triNo
}

func istioSourceMatches(s istioSource, from meshPod) tri {
	out := triYes
	for _, unread := range []json.RawMessage{s.RequestPrincipals,
		s.NotRequestPrincipals, s.RemoteIPBlocks, s.NotRemoteIPBlocks} {
		if len(unread) > 0 {
			out = triUnknown
		}
	}
	out = andTri(out, ipMatches(s.IPBlocks, s.NotIPBlocks, from.ip))
	return andTri(out, istioIdentity(s, from))
}

// istioIdentity judges the fields read from the peer certificate. A
// caller outside the mesh has none; one that might have it another way
// (ambient) is unknown.
func istioIdentity(s istioSource, from meshPod) tri {
	if s.Principals == nil && s.NotPrincipals == nil &&
		s.Namespaces == nil && s.NotNamespaces == nil &&
		s.ServiceAccounts == nil && s.NotServiceAccounts == nil {
		return triYes
	}
	meshed := from.has(istioProxy)
	if !meshed && (from.has(linkerdProxy) ||
		from.labels["istio.io/dataplane-mode"] == "ambient" ||
		from.nsLabels["istio.io/dataplane-mode"] == "ambient") {
		return triUnknown
	}
	ns, account := "", ""
	if meshed {
		ns, account = from.id.Namespace, from.account
	}
	out := triYes
	for _, field := range []struct {
		yes, no []string
		match   func(string) tri
	}{
		{s.Principals, s.NotPrincipals, principalMatcher(ns, account)},
		{s.Namespaces, s.NotNamespaces, textMatcher(ns)},
		{s.ServiceAccounts, s.NotServiceAccounts,
			accountMatcher(ns, account)},
	} {
		if field.yes != nil {
			out = andTri(out, anyOf(field.yes, field.match))
		}
		if field.no != nil {
			out = andTri(out, anyOf(field.no, field.match).not())
		}
	}
	return out
}

func anyOf(patterns []string, match func(string) tri) tri {
	out := triNo
	for _, p := range patterns {
		out = orTri(out, match(p))
	}
	return out
}

// textMatcher follows Istio's string matching: exact, "abc*", "*abc",
// and "*" for any non-empty value.
func textMatcher(value string) func(string) tri {
	return func(pattern string) tri {
		return triOf(istioText(pattern, value))
	}
}

func istioText(pattern, value string) bool {
	switch {
	case pattern == "*":
		return value != ""
	case strings.HasPrefix(pattern, "*"):
		return strings.HasSuffix(value, pattern[1:])
	case strings.HasSuffix(pattern, "*"):
		return strings.HasPrefix(value, pattern[:len(pattern)-1])
	}
	return pattern == value
}

// principalMatcher matches "<trust domain>/ns/<ns>/sa/<account>".
// "cluster.local" always means the mesh's own trust domain; kwatch does
// not know another name of it.
func principalMatcher(ns, account string) func(string) tri {
	return func(pattern string) tri {
		if ns == "" {
			return triNo
		}
		path := "/ns/" + ns + "/sa/" + account
		if istioText(pattern, "cluster.local"+path) {
			return triYes
		}
		domain, rest, found := strings.Cut(pattern, "/")
		if found && domain != "cluster.local" && !strings.Contains(domain,
			"*") && istioText("/"+rest, path) {
			return triUnknown
		}
		return triNo
	}
}

// accountMatcher matches "<namespace>/<service account>", exactly.
func accountMatcher(ns, account string) func(string) tri {
	return func(pattern string) tri {
		if !strings.Contains(pattern, "/") {
			return triUnknown
		}
		return triOf(ns != "" && pattern == ns+"/"+account)
	}
}

// ipMatches judges ipBlocks against the caller's address.
func ipMatches(blocks, not []string, ip net.IP) tri {
	out := triYes
	if blocks != nil {
		out = inBlocks(blocks, ip)
	}
	if not != nil {
		out = andTri(out, inBlocks(not, ip).not())
	}
	return out
}

func inBlocks(blocks []string, ip net.IP) tri {
	if ip == nil {
		return triUnknown
	}
	for _, block := range blocks {
		if single := net.ParseIP(block); single != nil {
			if single.Equal(ip) {
				return triYes
			}
			continue
		}
		_, network, err := net.ParseCIDR(block)
		if err != nil {
			return triUnknown
		}
		if network.Contains(ip) {
			return triYes
		}
	}
	return triNo
}
