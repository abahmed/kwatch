package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const ciliumAPI = "cilium.io/v2"

const dbSelector = `"endpointSelector":{"matchLabels":{"app":"db"}}`

func cnp(c *reachCluster, name, body string) inventory.EntityID {
	return c.object(ciliumAPI, "CiliumNetworkPolicy", "data", name,
		`"spec":{`+dbSelector+`,`+body+`}`)
}

func TestCiliumJudgesIngressRules(t *testing.T) {
	web := `"fromEndpoints":[{"matchLabels":{"k8s:app":"web",
		"io.kubernetes.pod.namespace":"shop"}}]`
	cases := map[string]struct {
		body string
		want kube.Verdict
	}{
		"empty rule allows nothing": {`"ingress":[{}]`, denied},
		"empty list does not apply": {`"ingress":[]`, allowed},
		"default deny off": {`"ingress":[{}],
			"enableDefaultDeny":{"ingress":false}`, allowed},
		"caller": {`"ingress":[{` + web + `}]`, allowed},
		"same namespace only": {`"ingress":[{"fromEndpoints":[{}]}]`,
			denied},
		"any namespace": {`"ingress":[{"fromEndpoints":[{
			"matchExpressions":[{"key":"k8s:io.kubernetes.pod.namespace",
			"operator":"Exists"}]}]}]`, allowed},
		"service account": {`"ingress":[{"fromEndpoints":[{"matchLabels":{
			"io.cilium.k8s.policy.serviceaccount":"web",
			"io.kubernetes.pod.namespace":"shop"}}]}]`, allowed},
		"reserved label": {`"ingress":[{"fromEndpoints":[{"matchLabels":
			{"reserved:world":""}}]}]`, unsure},
		"cluster entity": {`"ingress":[{"fromEntities":["cluster"]}]`,
			allowed},
		"world entity": {`"ingress":[{"fromEntities":["world"]}]`, denied},
		"new entity":   {`"ingress":[{"fromEntities":["moon"]}]`, unsure},
		"cidr never matches a pod": {`"ingress":[{"fromCIDR":
			["10.0.0.0/8"]}]`, denied},
		"port only": {`"ingress":[{"toPorts":[{"ports":
			[{"port":"5432","protocol":"TCP"}]}]}]`, allowed},
		"other port": {`"ingress":[{"toPorts":[{"ports":
			[{"port":"80"}]}]}]`, denied},
		"port range": {`"ingress":[{"toPorts":[{"ports":
			[{"port":"5000","endPort":6000}]}]}]`, allowed},
		"named port": {`"ingress":[{"toPorts":[{"ports":
			[{"port":"sql"}]}]}]`, unsure},
		"L7 allows at L4": {`"ingress":[{"toPorts":[{"ports":
			[{"port":"5432"}],"rules":{"http":[{}]}}]}]`, allowed},
		"server names": {`"ingress":[{"toPorts":[{"ports":
			[{"port":"5432"}],"serverNames":["a"]}]}]`, unsure},
		"authentication": {`"ingress":[{` + web +
			`,"authentication":{"mode":"required"}}]`, unsure},
		"requires":      {`"ingress":[{"fromRequires":[{}]}]`, unsure},
		"unknown field": {`"ingress":[{"fromNew":[]}]`, unsure},
		"deny wins": {`"ingress":[{` + web + `}],"ingressDeny":[{` + web +
			`}]`, denied},
		"other deny": {`"ingress":[{` + web + `}],"ingressDeny":[{
			"fromEntities":["world"]}]`, allowed},
	}
	for name, tc := range cases {
		c := meshCluster(t, "")
		cnp(c, "p", tc.body)
		assert.Equal(t, tc.want, c.judge("cilium").Verdict, name)
	}
}

func TestCiliumNamesTheDefaultDenyPolicyAndDrop(t *testing.T) {
	c := meshCluster(t, "")
	id := cnp(c, "p", `"ingress":[{}]`)

	got := c.judge("cilium")

	assert.Equal(t, []inventory.EntityID{id}, got.Policies)
	assert.True(t, got.ByOmission)
	assert.False(t, got.Egress)
	assert.Equal(t, kube.SignTimeout, got.Signs)
}

func TestCiliumJudgesEgressAndClusterwidePolicies(t *testing.T) {
	c := meshCluster(t, "")
	c.object(ciliumAPI, "CiliumClusterwideNetworkPolicy", "", "lock",
		`"specs":[{"endpointSelector":{},"egress":[{"toEndpoints":
		[{"matchLabels":{"app":"x"}}]}]}]`)

	got := c.judge("cilium")

	assert.Equal(t, denied, got.Verdict)
	assert.True(t, got.Egress)
}

func TestNetworkPolicyAndCiliumAllowancesAddUp(t *testing.T) {
	c := meshCluster(t, "")
	c.policy("data", denyAllIngress)
	cnp(c, "p", `"ingress":[{"fromEntities":["cluster"]}]`)

	_, blocked := kube.CallBlocked(c.m,
		inventory.CoreID(kube.KindPod, "shop", "web-0"),
		inventory.CoreID(kube.KindService, "data", "db"), 5432)

	assert.False(t, blocked, "the Cilium policy admits the caller")
	assert.Equal(t, allowed, c.judge("cilium").Verdict)
}

func TestCiliumDoesNotJudgeInvalidPolicies(t *testing.T) {
	c := meshCluster(t, "")
	c.object(ciliumAPI, "CiliumNetworkPolicy", "data", "bad", `"spec":{`+
		dbSelector+`,"ingress":[{}]},"status":{"conditions":[
		{"type":"Valid","status":"False"}]}`)

	assert.Equal(t, allowed, c.judge("cilium").Verdict)
}
