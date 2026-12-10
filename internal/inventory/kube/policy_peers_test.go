package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPeerNameSaysWhoAPolicyAdmits(t *testing.T) {
	assert.Equal(t, "pods app=admin",
		peerName(PolicyPeer{HasPods: true, Pods: "app=admin"}))
	assert.Equal(t, "namespaces team=ops",
		peerName(PolicyPeer{HasNS: true, Namespaces: "team=ops"}))
	assert.Equal(t, "addresses 10.0.0.0/8",
		peerName(PolicyPeer{CIDR: "10.0.0.0/8"}))
}
