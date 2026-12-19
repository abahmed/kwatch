package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// dependencyProbeScenarios are workloads that fail on a dependency
// outside the cluster that kwatch's own probe also reaches, or does not.
// The probe's connect and TLS handshake decide whether the dependency is
// blamed (down, expired certificate), blamed with a hedge (slow or an
// untrusted certificate, both seen from kwatch's pod only) or left out
// (it answers).
func dependencyProbeScenarios() []scenario {
	return []scenario{
		dependencyCertificateExpired(), dependencyNoRoute(),
		dependencySlowCallersTimeOut(), dependencySlowAppCrashes(),
		dependencySlowOneNode(), dependencyUntrustedCallersReject(),
		dependencyUpAppCrashes(), dependencyUntrustedRefusal(),
	}
}

const (
	// probeAPI is a partner HTTPS API on a TLS port.
	probeAPI = "api.partner.example.com:8443"
	// probeDB is a database outside the cluster.
	probeDB = "db.orders.example.com:5432"
)

// probeResult is what one round of kwatch's probe of a dependency
// recorded: the connect (latency, failure kind), the slow limit and the
// TLS state.
type probeResult struct {
	latency int
	slow    int
	tls     string
	// failure is the error text of a failed probe, kind its recorded
	// kind.
	failure, kind string
}

// probeDependency records one probe round of an external endpoint.
func (c *cluster) probeDependency(id inventory.EntityID, r probeResult) {
	attrs := map[string]inventory.Value{
		kube.AttrHealthy:   inventory.Bool(r.failure == ""),
		kube.AttrLatencyMS: inventory.Number(float64(r.latency)),
	}
	if r.slow > 0 {
		attrs[kube.AttrLatencySlowMS] = inventory.Number(float64(r.slow))
	}
	if r.tls != "" {
		attrs[kube.AttrTLSState] = inventory.Text(r.tls)
	}
	if r.failure != "" {
		attrs[kube.AttrProbeError] = inventory.Text(r.failure)
		attrs[kube.AttrProbeFailureKind] = inventory.Text(r.kind)
	}
	c.probed = append(c.probed, id)
	c.emit(inventory.Observation{
		Kind: inventory.Observed, Source: kube.ProbeSource, At: c.now,
		Entity: id, Attributes: attrs,
	})
}

// dependencyPool builds the Deployments "checkout", "cart" and "worker"
// of "shop", two replicas each on n1 and n2, whose environment names
// the dependency.
func dependencyPool(c *cluster, name, value string) []*workload {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	var pool []*workload
	for _, app := range []string{"checkout", "cart", "worker"} {
		w := c.deployment("shop", app, "registry.example.com/"+app+":3.2",
			2)
		configTemplate(w, func(spec *corev1.PodSpec) {
			spec.Containers[0].Env = []corev1.EnvVar{{Name: name,
				Value: value}}
		})
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n2"))
		pool = append(pool, w)
	}
	return pool
}

// crashRounds shows every replica of the pool crashing for five
// minutes with the same last words while kwatch probes the dependency
// each minute.
func crashRounds(
	c *cluster, pool []*workload, id inventory.EntityID, r probeResult,
	message string,
) {
	c.probeDependency(id, r)
	c.after(3 * time.Minute)
	for round := int32(1); round <= 5; round++ {
		c.probeDependency(id, r)
		for _, w := range pool {
			c.update(
				w.pod(0, "n1", crashLoop(1, "Error", message, round)),
				w.pod(1, "n2", crashLoop(1, "Error", message, round)))
			w.setReady(0)
			c.update(w.objects())
		}
		c.after(time.Minute)
	}
}

// dependencyCertificateExpired: the partner API's certificate expired;
// the probe's handshake fails on it and the callers quote the same
// x509 error. The dependency is the cause, not the checkout service.
func dependencyCertificateExpired() scenario {
	const text = `Post "https://` + probeAPI + `/v2/charges": tls: ` +
		`failed to verify certificate: x509: certificate has expired ` +
		`or is not yet valid: current time 2026-12-16T10:04:00Z is ` +
		`after 2026-12-15T23:59:59Z`
	return scenario{
		expect: expectation{
			Name: "dependency-probe-certificate-expired",
			Description: "A partner HTTPS API presents an expired " +
				"certificate: kwatch's TLS handshake fails on it and " +
				"the checkout replicas quote the same error.",
			Root: "external-endpoint//" + probeAPI, Tier: "notify",
			MaxMessages:  3,
			MustNotBlame: []string{"deployment/shop/checkout", "node//n1"},
		},
		build: func(c *cluster) {
			pool := dependencyPool(c, "PARTNER_API_URL",
				"https://"+probeAPI+"/v2")
			id := inventory.CoreID(kube.KindExternalEndpoint, "", probeAPI)
			crashRounds(c, pool, id, probeResult{latency: 40,
				failure: "tls: failed to verify certificate: x509: " +
					"certificate has expired or is not yet valid",
				kind: kube.FailureTLSExpired}, text)
		},
	}
}

// dependencyNoRoute: the database host has no route from kwatch's pod
// and the callers cannot connect either.
func dependencyNoRoute() scenario {
	const text = "org.postgresql.util.PSQLException: The connection " +
		"attempt failed. Caused by: java.net.NoRouteToHostException: " +
		"No route to host (Host unreachable) connecting to " + probeDB
	return scenario{
		expect: expectation{
			Name: "dependency-probe-no-route",
			Description: "A database outside the cluster has no route " +
				"from kwatch's pod; the checkout replicas cannot " +
				"connect to it either.",
			Root: "external-endpoint//" + probeDB, Tier: "notify",
			MaxMessages:  3,
			MustNotBlame: []string{"deployment/shop/checkout", "node//n1"},
		},
		build: func(c *cluster) {
			pool := dependencyPool(c, "DATABASE_URL",
				"postgres://checkout@"+probeDB+"/orders")
			id := inventory.CoreID(kube.KindExternalEndpoint, "", probeDB)
			crashRounds(c, pool, id, probeResult{latency: 5,
				failure: "dial tcp: connect: no route to host",
				kind:    kube.FailureNoRoute}, text)
		},
	}
}

// slowProbe is a probe that connects in 2.4 s against a 1 s limit.
var slowProbe = probeResult{latency: 2400, slow: 1000}

// dependencySlowCallersTimeOut: the database connects slowly from
// kwatch and both replicas time out calling it. The dependency is the
// likely cause, worded as seen from kwatch.
func dependencySlowCallersTimeOut() scenario {
	const text = "org.postgresql.util.PSQLException: The connection " +
		"attempt failed. Caused by: java.net.SocketTimeoutException: " +
		"connect timed out connecting to " + probeDB
	return scenario{
		expect: expectation{
			Name: "dependency-probe-slow-callers-time-out",
			Description: "A database outside the cluster takes 2.4 " +
				"seconds to accept a connection from kwatch's pod and " +
				"the checkout replicas time out connecting to it.",
			Root: "external-endpoint//" + probeDB, Tier: "notify",
			MaxMessages: 3, Ambiguous: true,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: func(c *cluster) {
			pool := dependencyPool(c, "DATABASE_URL",
				"postgres://checkout@"+probeDB+"/orders")
			id := inventory.CoreID(kube.KindExternalEndpoint, "", probeDB)
			crashRounds(c, pool, id, slowProbe, text)
		},
	}
}

// dependencySlowAppCrashes: the same slow probe, but the replicas crash
// on an error of their own that names no failed call. A slow connect
// from kwatch's pod is no reason to blame the database.
func dependencySlowAppCrashes() scenario {
	const text = "panic: runtime error: invalid memory address or nil " +
		"pointer dereference [signal SIGSEGV] in orders.(*Cart).Total"
	return scenario{
		expect: expectation{
			Name: "dependency-probe-slow-app-crashes",
			Description: "The checkout replicas crash on a nil pointer " +
				"in their own code while the database they use " +
				"connects slowly from kwatch's pod.",
			Root: "deployment/shop/checkout", Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{"external-endpoint//" + probeDB,
				"node//n1"},
		},
		build: func(c *cluster) {
			pool := dependencyPool(c, "DATABASE_URL",
				"postgres://checkout@"+probeDB+"/orders")
			id := inventory.CoreID(kube.KindExternalEndpoint, "", probeDB)
			crashRounds(c, pool[:1], id, slowProbe, text)
		},
	}
}

// dependencySlowOneNode: only the replicas on n3 time out; the ones on
// n1 and n2 work. The path from n3 is what differs, not the database,
// even though the database connects slowly from kwatch's pod.
func dependencySlowOneNode() scenario {
	const text = "dial tcp " + rcaExternalDB + ": i/o timeout"
	return scenario{
		expect: expectation{
			Name: "dependency-probe-slow-one-node",
			Description: "Only the replicas on n3 time out on an " +
				"external database that connects slowly from " +
				"kwatch's pod; the replicas on other nodes work.",
			Root: "node//n3", Tier: "notify", MaxMessages: 3,
			Ambiguous: true,
			MustNotBlame: []string{"external-endpoint//" + rcaExternalDB,
				"zone//zone-a"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"),
				c.node("n3", "zone-a"))
			pool := rcaDatabasePool(c, 3, []string{"n1", "n2", "n3"})
			db := inventory.CoreID(kube.KindExternalEndpoint, "",
				rcaExternalDB)
			c.probeDependency(db, slowProbe)
			c.after(3 * time.Minute)
			for round := int32(1); round <= 5; round++ {
				c.probeDependency(db, slowProbe)
				for _, w := range pool {
					c.update(w.pod(2, "n3", crashLoop(1, "Error", text,
						round)))
					w.setReady(2)
					c.update(w.objects())
				}
				c.after(time.Minute)
			}
		},
	}
}

// untrustedProbe is a probe that connects but finds the certificate
// signed by an authority kwatch does not know.
var untrustedProbe = probeResult{latency: 35, tls: kube.TLSUntrusted}

// dependencyUntrustedCallersReject: the partner API's certificate
// chains to a private authority; kwatch and the callers both reject it.
func dependencyUntrustedCallersReject() scenario {
	const text = `Post "https://` + probeAPI + `/v2/charges": tls: ` +
		`failed to verify certificate: x509: certificate signed by ` +
		`unknown authority`
	return scenario{
		expect: expectation{
			Name: "dependency-probe-untrusted-callers-reject",
			Description: "A partner HTTPS API presents a certificate " +
				"from an authority neither kwatch's pod nor the " +
				"checkout replicas trust.",
			Root: "external-endpoint//" + probeAPI, Tier: "notify",
			MaxMessages: 3, Ambiguous: true,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: func(c *cluster) {
			pool := dependencyPool(c, "PARTNER_API_URL",
				"https://"+probeAPI+"/v2")
			id := inventory.CoreID(kube.KindExternalEndpoint, "", probeAPI)
			crashRounds(c, pool, id, untrustedProbe, text)
		},
	}
}

// dependencyUpAppCrashes: the dependency connects fast and its
// certificate verifies, and the replicas crash on their own error. The
// dependency answers, so it is not blamed.
func dependencyUpAppCrashes() scenario {
	const text = "panic: runtime error: index out of range [3] with " +
		"length 3 in orders.(*Cart).Lines"
	return scenario{
		expect: expectation{
			Name: "dependency-probe-up-app-crashes",
			Description: "The checkout replicas crash on an index " +
				"error of their own while the partner API connects in " +
				"40 ms and its certificate verifies from kwatch.",
			Root: "deployment/shop/checkout", Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{"external-endpoint//" + probeAPI,
				"node//n1"},
		},
		build: func(c *cluster) {
			pool := dependencyPool(c, "PARTNER_API_URL",
				"https://"+probeAPI+"/v2")
			id := inventory.CoreID(kube.KindExternalEndpoint, "", probeAPI)
			crashRounds(c, pool[:1], id, probeResult{latency: 40, slow: 1000,
				tls: kube.TLSOK}, text)
		},
	}
}

// dependencyUntrustedRefusal: kwatch finds the certificate signed by
// an authority it does not know, but the replicas quote a refusal, which
// has nothing to do with trust. The handshake from kwatch is no reason
// to blame the dependency.
func dependencyUntrustedRefusal() scenario {
	const text = "dial tcp " + probeDB + ": connect: connection refused"
	return scenario{
		expect: expectation{
			Name: "dependency-probe-untrusted-refusal-answers",
			Description: "The checkout replicas are refused by a " +
				"database that accepts kwatch's connection, whose " +
				"certificate kwatch does not trust.",
			Root: "deployment/shop/checkout", Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{"external-endpoint//" + probeDB,
				"node//n1"},
		},
		build: func(c *cluster) {
			pool := dependencyPool(c, "DATABASE_URL",
				"postgres://checkout@"+probeDB+"/orders")
			id := inventory.CoreID(kube.KindExternalEndpoint, "", probeDB)
			crashRounds(c, pool[:1], id, probeResult{latency: 20,
				tls: kube.TLSUntrusted}, text)
		},
	}
}
