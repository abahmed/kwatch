package scenarios

import (
	"time"
)

// pageUnchangedScenarios are pages that stay open for weeks.
func pageUnchangedScenarios() []scenario {
	return []scenario{pageUnchangedForWeeks()}
}

// pageUnchangedForWeeks: the only API pod behind the shop Ingress
// crash-loops for three weeks on the same error and nobody fixes it.
// It pages once; after a week with nothing new its weekly reminder is
// the update that lowers it to a notification, and the weekly
// reminders that follow do not page.
func pageUnchangedForWeeks() scenario {
	return scenario{
		expect: expectation{
			Name: "page-unchanged-for-weeks",
			Description: "The only pod behind an Ingress crash-loops " +
				"on the same error for three weeks.",
			Root: "deployment/shop/api", Tier: "page", MaxMessages: 5,
			MaxPages: 1, MustNotBlame: []string{"node//n1"},
			Tail: duration(time.Hour),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w := c.deployment("shop", "api",
				"registry.example.com/api:1.0", 1)
			c.list(w.objects())
			c.list(clusterService(c, "shop", "api", 8080))
			c.list(trafficIngress(c, "api", ""))
			c.after(5 * time.Minute)
			for restarts := int32(1); restarts <= 44; restarts++ {
				pod := w.pod(0, "n1", startedNow, crashLoop(1, "Error",
					"panic: missing key DB_PASSWORD", restarts))
				w.setReady(0)
				c.update(pod)
				c.update(w.objects())
				c.update(trafficUnreadySlice(c, "api", pod))
				c.after(12 * time.Hour)
			}
		},
	}
}
