package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
)

func TestOwnResolverIsEmptyWhenThePodAsksTheClusterDNS(t *testing.T) {
	servers := &corev1.PodDNSConfig{Nameservers: []string{"10.255.5.254"}}
	for want, spec := range map[string]corev1.PodSpec{
		"": {DNSPolicy: corev1.DNSClusterFirst, DNSConfig: servers},
		"dnsPolicy None, nameservers 10.255.5.254": {
			DNSPolicy: corev1.DNSNone, DNSConfig: servers},
		"dnsPolicy Default": {DNSPolicy: corev1.DNSDefault},
		"hostNetwork with dnsPolicy ClusterFirst": {HostNetwork: true,
			DNSPolicy: corev1.DNSClusterFirst},
	} {
		assert.Equal(t, want, ownResolver(spec))
	}
	assert.Empty(t, ownResolver(corev1.PodSpec{HostNetwork: true,
		DNSPolicy: corev1.DNSClusterFirstWithHostNet}))
}
