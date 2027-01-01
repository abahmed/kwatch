package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// nodeConditionLoneScenarios: a node-problem-detector condition is True
// on a node where one workload's pod crashes for a reason of its own. A
// condition next to one workload is no pattern: the node is not blamed.
func nodeConditionLoneScenarios() []scenario {
	return []scenario{
		nodeConditionLoneCrash("node-condition-lone-config-crash",
			"A node reports KernelDeadlock while one workload's pod "+
				"on it exits because a variable it needs is not set.",
			"deployment/shop/checkout",
			"Error: required environment variable STRIPE_KEY is not set"),
		nodeConditionLoneCrash("node-condition-lone-silent-crash",
			"A node reports KernelDeadlock while one workload's pod "+
				"on it exits with code 1 and writes nothing.",
			rootUnknown, ""),
	}
}

// nodeConditionLoneCrash builds checkout with a replica on n1 and on
// n2; n1 reports KernelDeadlock, then the replica on n1 crash-loops
// with line as its last output.
func nodeConditionLoneCrash(name, description, root, line string) scenario {
	return scenario{
		expect: expectation{
			Name: name, Description: description,
			Root: root, Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: func(c *cluster) {
			w := revisionBase(c, "", func(container *corev1.Container) {
				container.Env = []corev1.EnvVar{
					{Name: "LOG_LEVEL", Value: "info"}}
			})
			c.after(time.Minute)
			node := last(c, c.node("n1", "zone-a"))
			setNodeCondition(node, "KernelDeadlock", corev1.ConditionTrue,
				"AskedToRestart", "kernel has a deadlock warning", c.now)
			c.update(node)
			c.after(time.Minute)
			for restarts := int32(1); restarts <= 4; restarts++ {
				c.update(w.pod(0, "n1", startedNow, crashLoop(1, "Error",
					line, restarts)))
				c.after(2 * time.Minute)
			}
		},
	}
}
