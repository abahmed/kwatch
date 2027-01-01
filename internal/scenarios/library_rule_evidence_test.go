package scenarios

import (
	"time"
)

// ruleEvidenceScenarios hold failures whose error text, or whose history,
// shows that a rule's cause did not happen to them: a certificate that
// expired while the pods fail on another TLS error, a new policy beside
// an error only a server that answered can give, a probe port the pods
// were ready through, a resolver that is the cluster DNS, and a registry
// that refuses one repository while it serves others.
func ruleEvidenceScenarios() []scenario {
	return []scenario{
		certificateExpiredOtherTLSError(),
		policyBesideAnsweredCall("policy-created-before-tls-error",
			"a TLS error from the server it reached",
			"fatal: Post \"https://secrets.example.com/v1/auth\": tls: "+
				"failed to verify certificate: x509: certificate has "+
				"expired or is not yet valid"),
		policyBesideAnsweredCall("policy-created-before-unknown-host",
			"an unknown host the DNS server answered for",
			"fatal: dial tcp: lookup secrets.example.com on "+
				"10.96.0.10:53: no such host"),
		policyBesideAnsweredCall("policy-created-before-connection-refused",
			"a refused connection",
			"fatal: connect to secrets.example.com:8443 failed: "+
				"connection refused"),
		probePortReadyBefore(), probeLivenessPortAnsweredBefore(),
		resolverIsClusterDNS(), ownResolverDatabaseFailsLater(),
		registryRefusesOneRepository(), registryRefusesOneImage(),
	}
}

// certificateExpiredOtherTLSError: the service-b pods mount a client
// certificate that expired a day ago and run with it for twenty
// minutes. Then they crash because a server's certificate is signed by
// an authority they do not trust: nothing in the error is about expiry,
// and they ran fine long after the certificate ended. The expired Secret
// is a true finding of its own, not the crash's cause. Twenty minutes is
// too short a run to clear their own trust settings, so the server is
// not the cause either: no cause is stated.
func certificateExpiredOtherTLSError() scenario {
	return scenario{
		expect: expectation{
			Name: "certificate-expired-pods-fail-on-unknown-authority",
			Description: "Pods run for twenty minutes with a mounted " +
				"certificate that expired a day ago, then crash on a " +
				"server certificate signed by an unknown authority.",
			Root: rootUnknown, Tier: "notify",
			MaxMessages: 3,
			Unrelated:   []string{"secret/shop/bank-client-tls"},
			MustNotBlame: []string{"secret/shop/bank-client-tls",
				"node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: buildCertificateExpiredOtherTLSError,
	}
}

func buildCertificateExpiredOtherTLSError(c *cluster) {
	w := certificatePool(c, c.start.Add(-24*time.Hour))
	c.after(20 * time.Minute)
	message := "fatal: Get \"https://api.partner.example/v2/health\": " +
		"tls: failed to verify certificate: x509: certificate signed " +
		"by unknown authority"
	for restarts := int32(1); restarts <= 6; restarts++ {
		c.update(w.pod(0, "n1", crashLoop(1, "Error", message, restarts)),
			w.pod(1, "n1", crashLoop(1, "Error", message, restarts)))
		w.setReady(0)
		c.update(w.objects())
		c.after(time.Minute)
	}
}

// policyBesideAnsweredCall: an egress policy that selects api is created
// a few minutes before api starts to crash, but api's error is one a
// dropped packet cannot give: the other side answered. The policy is not
// the cause; api is the root, with no cause stated.
func policyBesideAnsweredCall(name, what, message string) scenario {
	return scenario{
		expect: expectation{
			Name: name,
			Description: "A new egress policy selects a Deployment " +
				"whose pods then crash on " + what + ".",
			Root: rootUnknown, Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{
				"networkpolicy/service-b/restrict-egress",
				"node//n1", "node//n2"},
		},
		build: func(c *cluster) {
			buildPolicyBesideAnsweredCall(c, message)
		},
	}
}

func buildPolicyBesideAnsweredCall(c *cluster, message string) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	api := c.deployment("service-b", "api",
		"registry.example.com/service-i:6", 2)
	worker := c.deployment("service-b", "worker",
		"registry.example.com/service-i-worker:6", 2)
	for _, w := range []*workload{api, worker} {
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	}
	c.after(time.Minute)
	c.create(clusterEgressPolicy(c, api))
	c.after(3 * time.Minute)
	for restarts := int32(1); restarts <= 5; restarts++ {
		c.update(api.pod(0, "n1", crashLoop(1, "Error", message, restarts)),
			api.pod(1, "n2", crashLoop(1, "Error", message, restarts)))
		api.setReady(0)
		c.update(api.objects())
		c.after(time.Minute)
	}
}
