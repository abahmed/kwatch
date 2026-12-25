package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func linkerdObject(c *reachCluster, kind, name, spec string) {
	c.object(linkerdAPI, kind, "data", name, `"spec":{`+spec+`}`)
}

func tlsRefs(c *reachCluster, refs string) {
	linkerdObject(c, "MeshTLSAuthentication", "m",
		`"identityRefs":[`+refs+`]`)
	authorize(c, `{"kind":"MeshTLSAuthentication","name":"m"}`)
}

func serverAuthz(c *reachCluster, client string) {
	linkerdObject(c, "ServerAuthorization", "s",
		`"server":{"name":"db"},"client":{`+client+`}`)
}

func TestLinkerdJudgesEveryAuthorization(t *testing.T) {
	cases := map[string]struct {
		build func(*reachCluster)
		want  kube.Verdict
	}{
		"namespace target": {func(c *reachCluster) {
			linkerdObject(c, "AuthorizationPolicy", "n", `"targetRef":
				{"kind":"Namespace","name":"data"},
				"requiredAuthenticationRefs":[{"kind":"ServiceAccount",
				"name":"web","namespace":"shop"}]`)
		}, allowed},
		"other server": {func(c *reachCluster) {
			linkerdObject(c, "AuthorizationPolicy", "o", `"targetRef":
				{"kind":"Server","name":"x"}`)
		}, denied},
		"nothing required": {func(c *reachCluster) {
			authorize(c, "")
		}, unsure},
		"new ref kind": {func(c *reachCluster) {
			authorize(c, `{"kind":"Group","name":"g"}`)
		}, unsure},
		"unreadable policy": {func(c *reachCluster) {
			linkerdObject(c, "AuthorizationPolicy", "u", `"new":1`)
		}, unsure},
		"identity ref account": {func(c *reachCluster) {
			tlsRefs(c, `{"kind":"ServiceAccount","name":"web",
				"namespace":"shop"}`)
		}, allowed},
		"identity ref namespace": {func(c *reachCluster) {
			tlsRefs(c, `{"kind":"Namespace","name":"shop"}`)
		}, allowed},
		"identity ref unknown": {func(c *reachCluster) {
			tlsRefs(c, `{"kind":"Group","name":"g"}`)
		}, unsure},
		"unreadable identities": {func(c *reachCluster) {
			linkerdObject(c, "MeshTLSAuthentication", "m", `"new":1`)
			authorize(c, `{"kind":"MeshTLSAuthentication","name":"m"}`)
		}, unsure},
		"missing network": {func(c *reachCluster) {
			authorize(c, `{"kind":"NetworkAuthentication","name":"n"}`)
		}, unsure},
		"unreadable network": {func(c *reachCluster) {
			linkerdObject(c, "NetworkAuthentication", "n", `"new":1`)
			authorize(c, `{"kind":"NetworkAuthentication","name":"n"}`)
		}, unsure},
		"unauthenticated": {func(c *reachCluster) {
			serverAuthz(c, `"unauthenticated":true`)
		}, allowed},
		"any TLS": {func(c *reachCluster) {
			serverAuthz(c, `"meshTLS":{"unauthenticatedTLS":true}`)
		}, allowed},
		"listed identity": {func(c *reachCluster) {
			serverAuthz(c, `"meshTLS":{"identities":["*"]}`)
		}, allowed},
		"client networks": {func(c *reachCluster) {
			serverAuthz(c, `"unauthenticated":true,
				"networks":[{"cidr":"192.168.0.0/16"}]`)
		}, denied},
		"no client rule": {func(c *reachCluster) {
			serverAuthz(c, ``)
		}, unsure},
		"authorization of another server": {func(c *reachCluster) {
			linkerdObject(c, "ServerAuthorization", "s",
				`"server":{"name":"x"},"client":{"unauthenticated":true}`)
		}, denied},
		"unreadable authorization": {func(c *reachCluster) {
			linkerdObject(c, "ServerAuthorization", "s", `"new":1`)
		}, unsure},
	}
	for name, tc := range cases {
		c := meshCluster(t, "linkerd-proxy")
		server(c, "")
		tc.build(c)
		assert.Equal(t, tc.want, c.judge("linkerd").Verdict, name)
	}
}

func TestLinkerdReadsTheServerItself(t *testing.T) {
	for name, tc := range map[string]struct {
		spec string
		want kube.Verdict
	}{
		"port as text": {`"podSelector":{"matchLabels":{"app":"db"}},
			"port":"5432"`, denied},
		"other pods": {`"podSelector":{"matchLabels":{"app":"x"}},
			"port":5432`, unsure},
		"no selector": {`"port":5432`, unsure},
		"unreadable":  {`"new":1`, unsure},
	} {
		c := meshCluster(t, "linkerd-proxy")
		linkerdObject(c, "Server", "db", tc.spec)
		assert.Equal(t, tc.want, c.judge("linkerd").Verdict, name)
	}
}
