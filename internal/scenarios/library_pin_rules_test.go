package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// pinRuleScenarios pin a rule pair the shadowing report marks risky: a
// memory limit on CoreDNS against cluster DNS failing.
func pinRuleScenarios() []scenario {
	return append([]scenario{
		pinDNSMemoryLimit(), pinDNSScaledToZero(),
	}, pinRiskyScenarios()...)
}

// pinDNSMemoryLimit: CoreDNS is OOM-killed at a 70Mi limit and clients in
// two namespaces fail to resolve names. The limit on the CoreDNS
// Deployment is what to change; cluster DNS and its clients are the
// symptom, and the Services the failed lookups name are not "missing".
func pinDNSMemoryLimit() scenario {
	return scenario{
		expect: expectation{
			Name: "dns-oom-limit-cause-not-dns-or-clients",
			Description: "Both CoreDNS pods are OOM-killed at a 70Mi " +
				"limit and clients in two namespaces fail to resolve " +
				"names.",
			Root: "deployment/kube-system/coredns", Tier: "page",
			MaxMessages: 3, Tail: duration(5 * time.Minute),
			MustNotBlame: []string{"cluster-dns//cluster-dns",
				"deployment/shop/cart", "deployment/service-c/invoices",
				"service/shop/db", "service/service-c/service-b-api",
				"node//n1", "node//n2"},
		},
		build: func(c *cluster) { buildPinDNS(c, true) },
	}
}

// pinDNSScaledToZero: the same client failures while CoreDNS is scaled to
// zero. No container is killed, so cluster DNS is the root.
func pinDNSScaledToZero() scenario {
	return scenario{
		expect: expectation{
			Name: "dns-scaled-to-zero-cause-is-cluster-dns",
			Description: "CoreDNS is scaled to zero and clients in two " +
				"namespaces fail to resolve names.",
			Root: "cluster-dns//cluster-dns", Tier: "page",
			MaxMessages: 3, Tail: duration(5 * time.Minute),
			MustNotBlame: []string{"deployment/shop/cart",
				"deployment/service-c/invoices", "service/shop/db",
				"service/service-c/service-b-api", "node//n1", "node//n2"},
		},
		build: func(c *cluster) { buildPinDNS(c, false) },
	}
}

// buildPinDNS fails CoreDNS and its clients. With oom, CoreDNS has a
// 70Mi limit and both pods are OOM-killed; otherwise it is scaled to
// zero.
func buildPinDNS(c *cluster, oom bool) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
	dns := c.deployment("kube-system", "coredns",
		"registry.k8s.io/coredns/coredns:v1.11.1", 2)
	if oom {
		dns.rollout(lifecycleMemoryLimit("70Mi"))
		dns.setReady(2)
	}
	cart := c.deployment("shop", "cart", "registry.example.com/cart:3.1", 2)
	invoices := c.deployment("service-c", "invoices",
		"registry.example.com/invoices:1.8", 2)
	for _, w := range []*workload{dns, cart, invoices} {
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	}
	dnsTargets(c)
	c.probe(kube.ClusterDNS, "")
	c.after(time.Minute)
	if !oom {
		setReplicas(dns, 0)
		dns.setReady(0)
		c.update(dns.objects())
		c.remove(dns.pod(0, "n1"))
		c.remove(dns.pod(1, "n2"))
	}
	pinDNSFailures(c, dns, cart, invoices, oom)
}

func pinDNSFailures(c *cluster, dns, cart, invoices *workload, oom bool) {
	for n := int32(1); n <= 6; n++ {
		if oom {
			c.update(dns.pod(0, "n1", crashLoop(137, "OOMKilled", "", n)),
				dns.pod(1, "n2", crashLoop(137, "OOMKilled", "", n)))
			dns.setReady(0)
			c.update(dns.objects())
		}
		c.probe(kube.ClusterDNS, "lookup kubernetes.default.svc."+
			"cluster.local on 10.96.0.10:53: read udp 10.244.1.7:41234"+
			"->10.96.0.10:53: i/o timeout")
		if n >= 2 {
			clusterDNSVictims(c, cart, "db.shop.svc.cluster.local", n-1)
			clusterDNSVictims(c, invoices,
				"service-b-api.service-c.svc.cluster.local", n-1)
		}
		c.after(30 * time.Second)
	}
}
