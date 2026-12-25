package scenarios

import (
	"fmt"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// nodeServiceScenarios are faults a server or a node says of itself.
func nodeServiceScenarios() []scenario {
	return append(storeStateScenarios(),
		storeOutOfConnections(), storeInOtherNamespace(),
		kubeProxyStopped(), kubeProxyRestarted(), kubeProxyReplaced())
}

// storeOutOfConnections: the database is at its connection limit. Its
// callers crash with the driver's words, which name no address, and its
// own readiness probe fails with the same words.
func storeOutOfConnections() scenario {
	return scenario{
		expect: expectation{
			Name: "database-out-of-connections-callers-crash",
			Description: "The database takes no more connections: its own " +
				"readiness probe and four services fail with the same words.",
			Root: "statefulset/shop/orders-db", Tier: "notify",
			MaxMessages:  3,
			MustNotBlame: []string{"node//n1", "node//n2"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) { buildFullStore(c, "shop") },
	}
}

// storeInOtherNamespace is its look-alike: the database that is full
// belongs to another namespace, so the words alone convict nobody.
func storeInOtherNamespace() scenario {
	return scenario{
		expect: expectation{
			Name: "database-out-of-connections-in-another-namespace",
			Description: "Four services crash with a database refusal; the " +
				"database that says the same is another namespace's.",
			Root: "failure-signature//java.sql." +
				"sqlnontransientconnectionexception: too many connections",
			Tier: "notify", MaxMessages: 6,
			MustNotBlame: []string{"statefulset/billing/orders-db"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) { buildFullStore(c, "billing") },
	}
}

func buildFullStore(c *cluster, namespace string) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
	store := g10Sts(c, namespace, "orders-db", []string{"n1"}, nil)
	db := operatorBroker(c, store, 0, "n1")
	var callers []*workload
	for i := range 4 {
		w := c.deployment("shop", fmt.Sprintf("api-%d", i),
			fmt.Sprintf("registry.example.com/api-%d:1", i), 1)
		callers = append(callers, w)
		c.list(w.objects())
		c.list(w.pod(0, "n2"))
	}
	c.after(10 * time.Minute)
	const refusal = "Too many connections"
	for restarts := range int32(5) {
		c.warn(c.warningEvent(db, "Pod", "Unhealthy",
			"Readiness probe failed: ERROR 1040 (HY000): "+refusal,
			"kubelet", restarts+1))
		for _, w := range callers {
			c.update(w.pod(0, "n2", crashLoop(1, "Error",
				"java.sql.SQLNonTransientConnectionException: "+refusal,
				restarts+1)))
		}
		c.after(time.Minute)
	}
}

// proxyCase is one node's kube-proxy that goes from answering to state
// and, when back is set, answers again after it.
func proxyCase(c *cluster, state string, back time.Duration, all bool) {
	nodes := []string{"n1", "n2", "n3"}
	say := func(name, state string) {
		c.emit(kube.ProxyStateObservation(
			inventory.CoreID(kube.KindNode, "", name), state, c.now))
	}
	for i, name := range nodes {
		c.list(c.node(name, fmt.Sprintf("zone-%d", i)))
		say(name, kube.ProxyServes)
	}
	c.after(10 * time.Minute)
	for _, name := range nodes {
		if name == "n1" || all {
			say(name, state)
		}
	}
	if back > 0 {
		c.after(back)
		say("n1", kube.ProxyServes)
	}
	c.after(10 * time.Minute)
}

// kubeProxyStopped: kube-proxy of one node, a service of the machine,
// stopped. No Kubernetes object shows it.
func kubeProxyStopped() scenario {
	return scenario{
		expect: expectation{
			Name: "kube-proxy-stopped-on-one-node",
			Description: "kube-proxy stopped on n1 and answers on the " +
				"other nodes.",
			Root: "node//n1", Tier: "notify", MaxMessages: 1,
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) { proxyCase(c, kube.ProxyStopped, 0, false) },
	}
}

// kubeProxyRestarted is a look-alike: an upgrade restarts kube-proxy.
func kubeProxyRestarted() scenario {
	return scenario{
		expect: expectation{
			Name:        "kube-proxy-restarts-within-a-minute",
			Description: "kube-proxy on n1 restarts and answers again.",
			Quiet:       true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			proxyCase(c, kube.ProxyStopped, time.Minute, false)
		},
	}
}

// kubeProxyReplaced is a look-alike: the network plugin took over the
// Services and kube-proxy was removed from every node.
func kubeProxyReplaced() scenario {
	return scenario{
		expect: expectation{
			Name: "kube-proxy-removed-from-every-node",
			Description: "kube-proxy was removed on purpose and no " +
				"DaemonSet runs it any more.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) { proxyCase(c, kube.ProxyStopped, 0, true) },
	}
}
