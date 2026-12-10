package kube

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// maxPeersShown bounds the peers IngressPeers names.
const maxPeersShown = 3

// IngressPeers names who a NetworkPolicy admits ingress from, as
// "pods app=admin" or "namespace team=ops": the peers of its ingress
// rules, at most maxPeersShown joined by " or ". It is empty when the
// policy cannot be read, has no ingress rule, or any rule admits every
// peer (a rule with no peers), because then no caller is left out by
// peer.
func IngressPeers(r inventory.Reader, id inventory.EntityID) string {
	entity, ok := r.Entity(id)
	if !ok {
		return ""
	}
	rules, ok := ParsePolicyRules(entityText(entity, AttrPolicyRules))
	if !ok || len(rules.In) == 0 {
		return ""
	}
	var names []string
	for _, rule := range rules.In {
		if len(rule.Peers) == 0 {
			return ""
		}
		for _, peer := range rule.Peers {
			names = append(names, peerName(peer))
		}
	}
	if len(names) > maxPeersShown {
		names = append(names[:maxPeersShown], "others")
	}
	return strings.Join(names, " or ")
}

func peerName(peer PolicyPeer) string {
	switch {
	case peer.CIDR != "":
		return "addresses " + peer.CIDR
	case peer.HasNS && peer.HasPods:
		return "pods " + selectorWords(peer.Pods) + " in namespaces " +
			selectorWords(peer.Namespaces)
	case peer.HasNS:
		return "namespaces " + selectorWords(peer.Namespaces)
	}
	return "pods " + selectorWords(peer.Pods)
}

// selectorWords is a label selector, "all" when it is empty.
func selectorWords(sel string) string {
	if sel == "" {
		return "all"
	}
	return sel
}
