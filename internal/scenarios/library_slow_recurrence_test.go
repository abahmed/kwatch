package scenarios

import (
	"time"
)

// slowRecurrenceScenarios are failures that come back more slowly than
// the flap window counts, but soon enough to reopen their incident.
func slowRecurrenceScenarios() []scenario {
	return []scenario{oomEvery45Minutes(), oomRecursAfterRelease()}
}

// oomEvery45Minutes: a single-replica Deployment runs out of memory about
// every 45 minutes for four hours. Each time it crash-loops on OOMKilled
// for about 20 minutes, then runs for about 25. The gaps are longer
// than the flap window, so they never count as flaps, yet every return
// is within the reopen window of the resolve before it: it is one
// problem that keeps coming back. Its thread must not get a "healthy
// again" and a "failing again" for every cycle.
func oomEvery45Minutes() scenario {
	return scenario{
		expect: expectation{
			Name: "oom-every-45-minutes",
			Description: "A single-replica Deployment is OOMKilled " +
				"about every 45 minutes for four hours: about 20 " +
				"minutes of crash loop, then about 25 healthy.",
			Root: "deployment/shop/api-service", Tier: "notify",
			MaxMessages:  4,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(75 * time.Minute),
		},
		build: buildOOMEvery45Minutes,
	}
}

func buildOOMEvery45Minutes(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "api-service",
		"registry.example.com/api-service:4.2", 1)
	w.rollout(lifecycleMemoryLimit("512Mi"))
	c.list(w.objects())
	c.list(w.pod(0, "n1"))
	c.after(10 * time.Minute)
	restarts := int32(0)
	for cycle := range 5 {
		restarts = oomSpan(c, w, restarts, 20*time.Minute)
		recoverFor(c, w,
			25*time.Minute+time.Duration(cycle%2)*3*time.Minute)
	}
}

// oomSpan keeps the workload's only pod OOMKilled and in back-off for d,
// one more restart every two minutes, and returns the restart count.
func oomSpan(
	c *cluster, w *workload, restarts int32, d time.Duration,
) int32 {
	w.setReady(0)
	c.update(w.objects())
	for spent := time.Duration(0); spent < d; spent += 2 * time.Minute {
		restarts++
		c.update(w.pod(0, "n1",
			crashLoop(137, "OOMKilled", "", restarts)))
		c.after(2 * time.Minute)
	}
	return restarts
}
