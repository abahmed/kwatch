package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func ports(list string) string {
	return `"ingress":[{"toPorts":[{"ports":[` + list + `]}]}]`
}

func from(selector string) string {
	return `"ingress":[{"fromEndpoints":[` + selector + `]}]`
}

func expr(key, op, value string) string {
	return `{"matchExpressions":[{"key":"` + key + `","operator":"` + op +
		`","values":["` + value + `"]}]}`
}

func TestCiliumJudgesPortsAndSelectors(t *testing.T) {
	shop := `"io.kubernetes.pod.namespace":"shop"`
	cases := map[string]struct {
		body string
		want kube.Verdict
	}{
		"no port listed": {`"ingress":[{"toPorts":[{}]}]`, unsure},
		"other protocol": {ports(`{"port":"5432","protocol":"UDP"}`),
			denied},
		"any protocol": {ports(`{"port":"5432","protocol":"ANY"}`),
			allowed},
		"below a range": {ports(`{"port":"80","endPort":90}`), denied},
		"port zero":     {ports(`{"port":"0"}`), unsure},
		"icmp only":     {`"ingress":[{"icmps":[{}]}]`, denied},
		"nodes":         {`"ingress":[{"fromNodes":[{}]}]`, unsure},
		"not in":        {from(expr("app", "NotIn", "x")), denied},
		"exists": {from(`{` + `"matchLabels":{` + shop + `},` +
			`"matchExpressions":[{"key":"app","operator":"Exists"}]}`),
			allowed},
		"does not exist": {from(expr("app", "DoesNotExist", "")), denied},
		"new operator": {from(`{"matchLabels":{` + shop + `},"matchExpressions":
			[{"key":"app","operator":"Near"}]}`), unsure},
		"namespace labels": {from(
			`{"matchLabels":{"io.cilium.k8s.namespace.labels.team":"a"}}`),
			unsure},
	}
	for name, tc := range cases {
		c := meshCluster(t, "")
		cnp(c, "p", tc.body)
		assert.Equal(t, tc.want, c.judge("cilium").Verdict, name)
	}
}

func TestCiliumJudgesEgressRules(t *testing.T) {
	cases := map[string]struct {
		body string
		want kube.Verdict
	}{
		"fqdn":          {`"egress":[{"toFQDNs":[{}]}]`, unsure},
		"services":      {`"egress":[{"toServices":[{}]}]`, unsure},
		"address":       {`"egress":[{"toCIDR":["10.0.0.0/8"]}]`, denied},
		"requires":      {`"egress":[{"toRequires":[{}]}]`, unsure},
		"deny":          {`"egressDeny":[{"toEntities":["all"]}]`, denied},
		"unjudged deny": {`"egressDeny":[{"toGroups":[{}]}]`, unsure},
		"default deny off": {`"egress":[{}],
			"enableDefaultDeny":{"egress":false}`, allowed},
	}
	for name, tc := range cases {
		c := meshCluster(t, "")
		c.object(ciliumAPI, "CiliumNetworkPolicy", "shop", "p",
			`"spec":{"endpointSelector":{},`+tc.body+`}`)
		assert.Equal(t, tc.want, c.judge("cilium").Verdict, name)
	}
}

func TestCiliumSkipsHostRulesAndUnreadableSelections(t *testing.T) {
	cases := map[string]struct {
		body string
		want kube.Verdict
	}{
		"host policy": {`"spec":{"nodeSelector":{},"ingress":[{}]}`,
			allowed},
		"unknown key": {`"spec":{"endpointSelector":{"matchLabels":
			{"reserved:init":""}},"ingress":[{}]}`, unsure},
		"unknown field": {`"spec":{"endpointSelector":{},"new":1}`, unsure},
		"no selector":   {`"spec":{"ingress":[{}]}`, allowed},
	}
	for name, tc := range cases {
		c := meshCluster(t, "")
		c.object(ciliumAPI, "CiliumNetworkPolicy", "data", "p", tc.body)
		assert.Equal(t, tc.want, c.judge("cilium").Verdict, name)
	}
}

func TestCiliumDoesNotJudgeTheHostNetwork(t *testing.T) {
	c := meshCluster(t, "")
	c.load(kube.PodSchema{}, &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web-0", Namespace: "shop"},
		Spec:       corev1.PodSpec{HostNetwork: true}})
	cnp(c, "p", `"ingress":[{}]`)

	assert.Equal(t, unsure, c.judge("cilium").Verdict)
}

func TestNetworkPolicyAllowanceAdmitsWhatCiliumLeavesOut(t *testing.T) {
	c := meshCluster(t, "")
	c.policy("data", networkingv1.NetworkPolicySpec{
		Ingress: []networkingv1.NetworkPolicyIngressRule{{}}})
	cnp(c, "p", `"ingress":[{}]`)

	assert.Equal(t, allowed, c.judge("cilium").Verdict)
}

func TestUnreadableCiliumPolicyLeavesANetworkPolicyUnproven(t *testing.T) {
	c := meshCluster(t, "")
	c.policy("data", denyAllIngress)
	cnp(c, "p", `"new":1`)

	_, blocked := kube.CallBlocked(c.m,
		inventory.CoreID(kube.KindPod, "shop", "web-0"),
		inventory.CoreID(kube.KindService, "data", "db"), 5432)

	assert.False(t, blocked)
}
