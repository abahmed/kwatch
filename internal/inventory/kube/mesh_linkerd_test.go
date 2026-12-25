package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const linkerdAPI = "policy.linkerd.io/v1beta3"

func server(c *reachCluster, extra string) {
	c.object(linkerdAPI, "Server", "data", "db", `"spec":{"podSelector":
		{"matchLabels":{"app":"db"}},"port":5432`+extra+`}`)
}

// authorize targets the Server with an AuthorizationPolicy.
func authorize(c *reachCluster, refs string) {
	c.object(linkerdAPI, "AuthorizationPolicy", "data", "a", `"spec":{
		"targetRef":{"group":"policy.linkerd.io","kind":"Server",
		"name":"db"},"requiredAuthenticationRefs":[`+refs+`]}`)
}

func meshTLS(c *reachCluster, identities string) {
	c.object(linkerdAPI, "MeshTLSAuthentication", "data", "m",
		`"spec":{"identities":[`+identities+`]}`)
	authorize(c, `{"kind":"MeshTLSAuthentication","name":"m"}`)
}

const idSuffix = `.serviceaccount.identity.linkerd.cluster.local`

func TestLinkerdJudgesTheServerOfThePort(t *testing.T) {
	cases := map[string]struct {
		build func(*reachCluster)
		want  kube.Verdict
	}{
		"no server": {func(*reachCluster) {}, unsure},
		"other port": {func(c *reachCluster) {
			c.object(linkerdAPI, "Server", "data", "x", `"spec":{
				"podSelector":{"matchLabels":{"app":"db"}},"port":80}`)
		}, unsure},
		"named port": {func(c *reachCluster) {
			c.object(linkerdAPI, "Server", "data", "x", `"spec":{
				"podSelector":{"matchLabels":{"app":"db"}},"port":"sql"}`)
		}, unsure},
		"no authorization": {func(c *reachCluster) { server(c, "") }, denied},
		"audit": {func(c *reachCluster) {
			server(c, `,"accessPolicy":"audit"`)
		}, allowed},
		"other default": {func(c *reachCluster) {
			server(c, `,"accessPolicy":"cluster-authenticated"`)
		}, unsure},
		"identity": {func(c *reachCluster) {
			server(c, "")
			meshTLS(c, `"web.shop`+idSuffix+`"`)
		}, allowed},
		"any identity": {func(c *reachCluster) {
			server(c, "")
			meshTLS(c, `"*"`)
		}, allowed},
		"namespace wildcard": {func(c *reachCluster) {
			server(c, "")
			meshTLS(c, `"*.shop`+idSuffix+`"`)
		}, allowed},
		"other identity": {func(c *reachCluster) {
			server(c, "")
			meshTLS(c, `"api.shop`+idSuffix+`"`)
		}, denied},
		"other trust domain": {func(c *reachCluster) {
			server(c, "")
			meshTLS(c, `"web.shop.serviceaccount.identity.l.corp"`)
		}, unsure},
		"service account ref": {func(c *reachCluster) {
			server(c, "")
			authorize(c, `{"kind":"ServiceAccount","name":"web",
				"namespace":"shop"}`)
		}, allowed},
		"missing authentication": {func(c *reachCluster) {
			server(c, "")
			authorize(c, `{"kind":"MeshTLSAuthentication","name":"gone"}`)
		}, unsure},
		"route target": {func(c *reachCluster) {
			server(c, "")
			c.object(linkerdAPI, "AuthorizationPolicy", "data", "r",
				`"spec":{"targetRef":{"kind":"HTTPRoute","name":"r"},
				"requiredAuthenticationRefs":[]}`)
		}, unsure},
		"network": {func(c *reachCluster) {
			server(c, "")
			c.object(linkerdAPI, "NetworkAuthentication", "data", "n",
				`"spec":{"networks":[{"cidr":"10.0.0.0/8",
				"except":["10.0.0.5/32"]}]}`)
			authorize(c, `{"kind":"NetworkAuthentication","name":"n"}`)
		}, denied},
		"server authorization": {func(c *reachCluster) {
			server(c, "")
			c.object(linkerdAPI, "ServerAuthorization", "data", "s",
				`"spec":{"server":{"name":"db"},"client":{"meshTLS":
				{"serviceAccounts":[{"name":"web","namespace":"shop"}]}}}`)
		}, allowed},
		"server authorization selector": {func(c *reachCluster) {
			server(c, "")
			c.object(linkerdAPI, "ServerAuthorization", "data", "s",
				`"spec":{"server":{"selector":{}},"client":
				{"unauthenticated":true}}`)
		}, unsure},
	}
	for name, tc := range cases {
		c := meshCluster(t, "linkerd-proxy")
		tc.build(c)
		assert.Equal(t, tc.want, c.judge("linkerd").Verdict, name)
	}
}

func TestLinkerdSignsFollowTheProtocol(t *testing.T) {
	for protocol, want := range map[string]kube.DenialSign{
		"opaque": kube.SignRefused, "gRPC": kube.SignForbidden,
		"unknown": kube.SignRefused | kube.SignForbidden,
	} {
		c := meshCluster(t, "linkerd-proxy")
		server(c, `,"proxyProtocol":"`+protocol+`"`)
		assert.Equal(t, want, c.judge("linkerd").Signs, protocol)
	}
}

func TestLinkerdNeedsAProxy(t *testing.T) {
	c := meshCluster(t, "")
	server(c, "")

	assert.Equal(t, unsure, c.judge("linkerd").Verdict)
}
