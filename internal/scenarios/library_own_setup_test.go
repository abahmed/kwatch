package scenarios

import "time"

// ownSetupScenarios are look-alikes of the errors that name a workload's
// own setup: the same exit and the same waiting state, with words that
// name nothing.
func ownSetupScenarios() []scenario {
	return []scenario{abortWithoutReason(), createErrorWithoutReason()}
}

// abortWithoutReason: glibc aborts the program (exit 134) on a memory
// error of its own. The line says what stopped it, not why.
func abortWithoutReason() scenario {
	return scenario{
		expect: expectation{
			Name: "abort-heap-corruption-names-no-cause",
			Description: "Both replicas abort (exit 134) on \"double free " +
				"or corruption\"; nothing they depend on changed or fails.",
			Root: "deployment/shop/render", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "node//n2"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "render",
				"registry.example.com/render:4", 2)
			c.list(w.objects())
			c.after(time.Minute)
			for restarts := int32(1); restarts <= 6; restarts++ {
				for i, node := range []string{"n1", "n2"} {
					c.update(w.pod(i, node, crashLoop(134, "Error",
						"double free or corruption (out)", restarts)))
				}
				w.setReady(0)
				c.update(w.objects())
				c.after(time.Minute)
			}
		},
	}
}

// createErrorWithoutReason: the runtime gives up creating a container in
// time. The kubelet's answer names no setting of the workload.
func createErrorWithoutReason() scenario {
	return scenario{
		expect: expectation{
			Name: "create-container-deadline-names-no-cause",
			Description: "The container runtime answers " +
				"CreateContainerError with \"context deadline exceeded\" " +
				"for the one pod of a Deployment.",
			Root: "deployment/shop/render", Tier: "notify", MaxMessages: 2,
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "render",
				"registry.example.com/render:4", 1)
			c.list(w.objects())
			c.after(time.Minute)
			for range 6 {
				c.update(w.pod(0, "n1", waiting("CreateContainerError",
					"context deadline exceeded"), notReady))
				w.setReady(0)
				c.update(w.objects())
				c.after(time.Minute)
			}
		},
	}
}
