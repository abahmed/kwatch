package kube

import (
	corev1 "k8s.io/api/core/v1"
)

// AttrOwnResolver says how a pod looks names up when it does not ask the
// cluster DNS: its dnsPolicy, with the servers its dnsConfig names. A pod
// that asks the cluster DNS has none.
const AttrOwnResolver = "pod.resolver"

func ownResolver(spec corev1.PodSpec) string {
	switch {
	case spec.DNSPolicy == corev1.DNSNone:
		if words := dnsConfigWords(spec.DNSConfig); words != "" {
			return "dnsPolicy None, " + words
		}
		return "dnsPolicy None"
	case spec.DNSPolicy == corev1.DNSDefault:
		return "dnsPolicy Default"
	case spec.HostNetwork && spec.DNSPolicy == corev1.DNSClusterFirst:
		return "hostNetwork with dnsPolicy ClusterFirst"
	}
	return ""
}
