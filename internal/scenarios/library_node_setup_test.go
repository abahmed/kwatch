package scenarios

import "time"

// nodeSetupLookalike: the network agent's pod on n4 crash-loops, and new
// pods of two workloads there cannot set up their network. The node "cannot
// set up the pods it is given", but the agent seen failing on it says why.
func nodeSetupLookalike() scenario {
	return scenario{
		expect: g2Exp("node-setup-fails-network-agent-crashes",
			"The network agent crash-loops on one node; new pods of two "+
				"workloads there fail sandbox creation. The agent is the "+
				"cause, not the node.",
			"daemonset/kube-system/net-agent", "notify", "node//n4",
			"deployment/shop/service-a", "deployment/service-c/invoices").
			budget(3).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n4", "zone-a"))
			agent := g2Daemon(c, "kube-system", "net-agent", "n1", "n4")
			pool := gap2Spread(c, []string{"shop/service-a",
				"service-c/invoices"}, []string{"n1"})
			c.after(10 * time.Minute)
			setAgentCounts(agent, 2, 1)
			c.update(agent)
			for _, w := range pool {
				*w.deployment.Spec.Replicas = 2
				w.setReady(1)
				c.update(w.objects())
			}
			for round := int32(1); round <= 5; round++ {
				c.update(agentPod(c, agent, "n4", crashLoop(1, "Error",
					"fatal: cannot open device tun0", round*3)))
				for _, w := range pool {
					pod := w.pod(1, "n4", startedNow,
						gapPending(waiting("ContainerCreating", "")))
					c.update(pod)
					gapKubelet(c, pod, "FailedCreatePodSandBox", "Failed "+
						"to create pod sandbox: rpc error: code = Unknown "+
						"desc = failed to setup network for sandbox: "+
						"plugin type=\"net-agent\" failed (add): dial unix "+
						"/var/run/net-agent.sock: connect: connection "+
						"refused", round)
				}
				c.after(time.Minute)
			}
		},
	}
}
