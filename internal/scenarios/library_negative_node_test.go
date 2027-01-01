package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// negativeNodeScenarios hold look-alikes of a degraded node.
func negativeNodeScenarios() []scenario {
	return append([]scenario{negNodeConditionAppPanic()},
		nodeConditionLoneScenarios()...)
}

// negNodeConditionAppPanic: a node reports a node-problem-detector
// condition as True, and pods of two workloads on it, the only node with
// pods, turn unready. Both quote the same refused database address, so
// the node is a coincidence next to a shared cause.
func negNodeConditionAppPanic() scenario {
	return scenario{
		expect: expectation{
			Name: "node-condition-true-shared-database-refused",
			Description: "A node reports a problem-detector condition " +
				"while pods of two workloads on it fail readiness with " +
				"the same refused database address.",
			Root: "external-endpoint//10.20.4.8:5432", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "deployment/shop/cart",
				"deployment/shop/search"},
		},
		build: buildNegNodeCondition,
	}
}

func buildNegNodeCondition(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	apps := []*workload{
		c.deployment("shop", "cart", "registry.example.com/cart:5", 2),
		c.deployment("shop", "search", "registry.example.com/search:9", 2),
	}
	for _, w := range apps {
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n1"))
	}
	c.after(time.Minute)
	node := last(c, c.node("n1", "zone-a"))
	setNodeCondition(node, "KernelDeadlock", corev1.ConditionTrue,
		"AskedToRestart", "kernel has a deadlock warning", c.now)
	c.update(node)
	const refused = "Error: dial tcp 10.20.4.8:5432: connect: " +
		"connection refused"
	db := inventory.CoreID(kube.KindExternalEndpoint, "", "10.20.4.8:5432")
	for restarts := int32(1); restarts <= 5; restarts++ {
		c.probe(db, "dial tcp 10.20.4.8:5432: connect: connection refused")
		for _, w := range apps {
			c.update(w.pod(0, "n1", crashLoop(1, "Error", refused, restarts)),
				w.pod(1, "n1", crashLoop(1, "Error", refused, restarts)))
			w.setReady(0)
			c.update(w.objects())
		}
		c.after(time.Minute)
	}
}
