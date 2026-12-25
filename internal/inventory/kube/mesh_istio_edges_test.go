package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func fromSource(source string) string {
	return `"spec":{"rules":[{"from":[{"source":{` + source + `}}]}]}`
}

func toOperation(operation string) string {
	return `"spec":{"rules":[{"to":[{"operation":{` + operation + `}}]}]}`
}

func TestIstioJudgesSourcesAndOperations(t *testing.T) {
	cases := map[string]struct {
		body string
		want kube.Verdict
	}{
		"prefix":  {fromSource(`"namespaces":["sh*"]`), allowed},
		"suffix":  {fromSource(`"namespaces":["*op"]`), allowed},
		"any":     {fromSource(`"namespaces":["*"]`), allowed},
		"not ns":  {fromSource(`"notNamespaces":["shop"]`), denied},
		"account": {fromSource(`"serviceAccounts":["shop/web"]`), allowed},
		"account without namespace": {fromSource(
			`"serviceAccounts":["web"]`), unsure},
		"not account": {fromSource(
			`"notServiceAccounts":["shop/web"]`), denied},
		"not principal": {fromSource(
			`"notPrincipals":["cluster.local/ns/shop/sa/web"]`), denied},
		"other trust domain": {fromSource(
			`"principals":["corp/ns/shop/sa/web"]`), unsure},
		"other principal": {fromSource(
			`"principals":["corp/ns/shop/sa/api"]`), denied},
		"address":       {fromSource(`"ipBlocks":["10.0.0.5"]`), allowed},
		"other address": {fromSource(`"ipBlocks":["10.0.0.6"]`), denied},
		"block":         {fromSource(`"ipBlocks":["10.0.0.0/8"]`), allowed},
		"not block":     {fromSource(`"notIpBlocks":["10.0.0.0/8"]`), denied},
		"bad block":     {fromSource(`"ipBlocks":["ten"]`), unsure},
		"request principal": {fromSource(
			`"requestPrincipals":["*"]`), unsure},
		"port":           {toOperation(`"ports":["5432"]`), allowed},
		"other port":     {toOperation(`"ports":["80"]`), denied},
		"not port":       {toOperation(`"notPorts":["5432"]`), denied},
		"method":         {toOperation(`"methods":["GET"]`), unsure},
		"condition":      {`"spec":{"rules":[{"when":[{}]}]}`, unsure},
		"no rules":       {`"spec":{}`, denied},
		"unknown field":  {`"spec":{"rules":[{"new":1}]}`, unsure},
		"audit":          {`"spec":{"action":"AUDIT"}`, allowed},
		"custom":         {`"spec":{"action":"CUSTOM"}`, unsure},
		"waypoint bound": {`"spec":{"targetRefs":[{}]}`, allowed},
		"other workload": {`"spec":{"selector":{"matchLabels":
			{"app":"x"}}}`, allowed},
	}
	for name, tc := range cases {
		c := meshCluster(t, "istio-proxy")
		c.object(istioAPI, "AuthorizationPolicy", "data", "p", tc.body)
		assert.Equal(t, tc.want, c.judge("istio").Verdict, name)
	}
}

func TestIstioCannotReadTheIdentityOfAnotherMesh(t *testing.T) {
	c := newReachCluster(t)
	c.meshPod("shop", "web-0", "web", "10.0.0.5", "linkerd-proxy", nil)
	c.meshPod("data", "db-0", "db", "10.0.0.9", "istio-proxy",
		map[string]string{"app": "db"})
	c.dbService("data")
	c.object(istioAPI, "AuthorizationPolicy", "data", "p",
		fromSource(`"namespaces":["shop"]`))

	assert.Equal(t, unsure, c.judge("istio").Verdict)
}
