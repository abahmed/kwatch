package scenarios

import "time"

// articleScenarios are failures people write postmortems about.
func articleScenarios() []scenario {
	return []scenario{scaleUpOutOfAddresses(), corednsOutOfMemory(),
		cronJobStoppedCounting()}
}

// scaleUpOutOfAddresses: the autoscaler tries to add the node the pod
// needs, and the cloud has no address left in the subnet for it.
func scaleUpOutOfAddresses() scenario {
	return scenario{
		expect: expectation{
			Name: "scale-up-out-of-addresses",
			Description: "A pod waits for a node the autoscaler cannot " +
				"add: the subnet has no free address.",
			Root: "scheduling//Insufficient cpu", Tier: "notify",
			MaxMessages: 2, MustNotBlame: []string{"node//n1"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			fill := c.deployment("batch", "filler",
				"registry.example.com/filler:1.0", 1)
			fill.rollout(requestCPU("3500m"))
			c.list(fill.objects())
			c.list(fill.pod(0, "n1"))
			w := c.deployment("shop", "api",
				"registry.example.com/api:4.1", 1)
			w.rollout(requestCPU("2"))
			w.setReady(0)
			c.create(w.objects())
			message := "0/1 nodes are available: 1 Insufficient cpu. " +
				"preemption: 0/1 nodes are available: 1 No preemption " +
				"victims found for incoming pod."
			c.create(w.pod(0, "", pendingUnscheduled(message)))
			for range 6 {
				pendingForMinutes(c, w, message, 1)
				c.warn(c.warningEvent(last(c, w.pod(0, "")), "Pod",
					"FailedScaleUp", "Node scale up in zones zone-a "+
						"associated with this pod failed: IP space "+
						"exhausted. Pod is at risk of not being scheduled.",
					"cluster-autoscaler", 1))
			}
		},
	}
}

// corednsOutOfMemory: the cluster DNS is killed for memory again and
// again, and the apps only say that names do not resolve.
func corednsOutOfMemory() scenario {
	return scenario{
		expect: expectation{
			Name: "coredns-out-of-memory",
			Description: "CoreDNS pods are OOMKilled in a loop; apps in " +
				"two namespaces crash with name-resolution errors.",
			Root: "cluster-dns//cluster-dns", Tier: "page", MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "node//n2",
				"deployment/shop/cart", "deployment/service-c/invoices"},
		},
		build: func(c *cluster) {
			buildClusterDNSFailing(c, crashOutOfMemory)
		},
	}
}

func crashOutOfMemory(restarts int32) podState {
	return crashLoop(137, "OOMKilled", "", restarts)
}

// cronJobStoppedCounting: the controller was away for a day, then counts
// more than a hundred missed runs and refuses to start any.
func cronJobStoppedCounting() scenario {
	return scenario{
		expect: expectation{
			Name: "cronjob-stopped-counting",
			Description: "A CronJob is never started again: its " +
				"controller counts too many missed runs.",
			Root: "cronjob/shop/sync-stock", Tier: "notify",
			MaxMessages: 1,
		},
		build: func(c *cluster) {
			cron := scheduleCronJob(c, "shop", "sync-stock", "*/5 * * * *")
			cron.Status.LastScheduleTime = nil
			cron.Status.LastSuccessfulTime = nil
			c.list(cron)
			c.after(time.Minute)
			for n := int32(1); n <= 10; n++ {
				c.warn(c.warningEvent(cron, "CronJob",
					"TooManyMissedTimes", "too many missed start times. "+
						"Set or decrease .spec.startingDeadlineSeconds or "+
						"check clock skew", "cronjob-controller", n))
				c.after(time.Minute)
			}
		},
	}
}
