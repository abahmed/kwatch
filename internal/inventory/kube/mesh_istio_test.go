package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	istioAPI = "security.istio.io/v1"
	denied   = kube.VerdictDenied
	allowed  = kube.VerdictAllowed
	unsure   = kube.VerdictUnknown
)

func TestIstioJudgesOneAllowPolicy(t *testing.T) {
	cases := map[string]struct {
		spec string
		want kube.Verdict
	}{
		"no rules denies all": {`{}`, denied},
		"empty rule allows":   {`{"rules":[{}]}`, allowed},
		"other namespace": {`{"rules":[{"from":[{"source":
			{"namespaces":["ops"]}}]}]}`, denied},
		"own namespace": {`{"rules":[{"from":[{"source":
			{"namespaces":["sh*"]}}]}]}`, allowed},
		"not namespace": {`{"rules":[{"from":[{"source":
			{"notNamespaces":["shop"]}}]}]}`, denied},
		"principal": {`{"rules":[{"from":[{"source":
			{"principals":["cluster.local/ns/shop/sa/web"]}}]}]}`, allowed},
		"principal of another account": {`{"rules":[{"from":[{"source":
			{"principals":["cluster.local/ns/shop/sa/x"]}}]}]}`, denied},
		"other trust domain": {`{"rules":[{"from":[{"source":
			{"principals":["corp.example/ns/shop/sa/web"]}}]}]}`, unsure},
		"not principal": {`{"rules":[{"from":[{"source":
			{"notPrincipals":["*"]}}]}]}`, denied},
		"service account": {`{"rules":[{"from":[{"source":
			{"serviceAccounts":["shop/web"]}}]}]}`, allowed},
		"service account without namespace": {`{"rules":[{"from":[{
			"source":{"serviceAccounts":["web"]}}]}]}`, unsure},
		"ip block": {`{"rules":[{"from":[{"source":
			{"ipBlocks":["10.0.0.0/24"]}}]}]}`, allowed},
		"not ip block": {`{"rules":[{"from":[{"source":
			{"notIpBlocks":["10.0.0.5"]}}]}]}`, denied},
		"request principals": {`{"rules":[{"from":[{"source":
			{"requestPrincipals":["*"]}}]}]}`, unsure},
		"port": {`{"rules":[{"to":[{"operation":
			{"ports":["5432"]}}]}]}`, allowed},
		"other port": {`{"rules":[{"to":[{"operation":
			{"ports":["80"]}}]}]}`, denied},
		"not port": {`{"rules":[{"to":[{"operation":
			{"notPorts":["5432"]}}]}]}`, denied},
		"method": {`{"rules":[{"to":[{"operation":
			{"methods":["GET"]}}]}]}`, unsure},
		"method on another port": {`{"rules":[{"to":[{"operation":
			{"methods":["GET"],"ports":["80"]}}]}]}`, denied},
		"when": {`{"rules":[{"when":[{"key":"request.headers[x]",
			"values":["1"]}]}]}`, unsure},
		"unknown field": {`{"rules":[{"form":[]}]}`, unsure},
		"other selector": {`{"selector":{"matchLabels":{"app":"x"}}}`,
			allowed},
		"waypoint policy": {`{"targetRefs":[{"name":"w"}]}`, allowed},
		"custom":          {`{"action":"CUSTOM","provider":{}}`, unsure},
		"audit":           {`{"action":"AUDIT","rules":[{}]}`, allowed},
	}
	for name, tc := range cases {
		c := meshCluster(t, "istio-proxy")
		c.object(istioAPI, "AuthorizationPolicy", "data", "p",
			`"spec":`+tc.spec)
		got := c.judge("istio")
		assert.Equal(t, tc.want, got.Verdict, name)
	}
}

func TestIstioDenyWinsAndNamesItsPolicy(t *testing.T) {
	c := meshCluster(t, "istio-proxy")
	c.object(istioAPI, "AuthorizationPolicy", "data", "all",
		`"spec":{"rules":[{}]}`)
	deny := c.object(istioAPI, "AuthorizationPolicy", "istio-system",
		"no-shop", `"spec":{"action":"DENY","rules":[{"from":[{"source":
		{"namespaces":["shop"]}}]}]}`)

	got := c.judge("istio")

	assert.Equal(t, denied, got.Verdict)
	assert.Equal(t, deny, got.Policies[0])
	assert.False(t, got.ByOmission)
	assert.Equal(t, kube.SignRBAC, got.Signs)
}

func TestIstioIsUnknownWithAnUnjudgedDenyOrNoSidecar(t *testing.T) {
	c := meshCluster(t, "istio-proxy")
	c.object(istioAPI, "AuthorizationPolicy", "data", "d",
		`"spec":{"action":"DENY","rules":[{"to":[{"operation":
		{"paths":["/x"]}}]}]}`)
	assert.Equal(t, unsure, c.judge("istio").Verdict)

	bare := meshCluster(t, "")
	bare.object(istioAPI, "AuthorizationPolicy", "data", "p", `"spec":{}`)
	assert.Equal(t, unsure, bare.judge("istio").Verdict)
}

func TestIstioSkipsDryRunAndReadsAnUnmeshedCaller(t *testing.T) {
	c := newReachCluster(t)
	c.meshPod("shop", "web-0", "web", "10.0.0.5", "", nil)
	c.meshPod("data", "db-0", "db", "10.0.0.9", "istio-proxy",
		map[string]string{"app": "db"})
	c.dbService("data")
	c.object(istioAPI, "AuthorizationPolicy", "data", "p",
		`"spec":{"rules":[{"from":[{"source":{"namespaces":["shop"]}}]}]}`)

	assert.Equal(t, denied, c.judge("istio").Verdict,
		"a caller outside the mesh has no identity")

	dry := meshCluster(t, "istio-proxy")
	dry.dryRun("data", "p")
	assert.Equal(t, allowed, dry.judge("istio").Verdict)
}
