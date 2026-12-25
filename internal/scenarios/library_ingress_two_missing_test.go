package scenarios

import "time"

// ingressTwoMissing: a new Ingress names a Service and a TLS Secret and
// neither exists. The missing Service is what takes the route down; the
// Secret, noticed minutes later, changes neither cause nor message.
func ingressTwoMissing() scenario {
	return scenario{
		expect: expectation{
			Name: "ingress-service-and-tls-secret-missing",
			Description: "A new Ingress routes to a Service that does not " +
				"exist, and its TLS Secret does not exist either.",
			Root: "service/shop/web", Tier: "page", MaxMessages: 1,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(2 * time.Minute)
			c.create(trafficIngress(c, "web", "web-tls"))
			c.after(20 * time.Minute)
		},
	}
}
