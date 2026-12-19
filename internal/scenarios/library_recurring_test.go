package scenarios

import "time"

// recurringScenarios are failures that come back again and again, and
// incidents that were told before something held them back.
func recurringScenarios() []scenario {
	return []scenario{
		keepsComingBack(), returnWithNewCause(), maintenanceAfterTold(),
	}
}

// recurringMessage is what the crash loop of the recurring scenarios
// logs.
const recurringMessage = "panic: mailer: smtp relay rejected the credentials"

// cycleCrashes fails the mailer for six minutes, then lets it be healthy
// for the quiet that follows, and does it n times. The quiet is longer
// than a flap is counted over and than a first resolve waits, but shorter
// than the hold of a failure that came back soon after a told resolve.
func cycleCrashes(c *cluster, w *workload, n int) {
	for range n {
		crashFor(c, w, recurringMessage, 6*time.Minute)
		recoverFor(c, w, 36*time.Minute)
	}
}

// mailerWorkload lists node n1 and a single-replica mailer.
func mailerWorkload(c *cluster) *workload {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "mailer", "registry.example.com/mailer:2", 1)
	c.list(w.objects())
	c.list(w.pod(0, "n1"))
	c.after(time.Minute)
	return w
}

// keepsComingBack: a crash-looping Deployment recovers and fails again
// five times in about four hours, each time after a quiet too long to
// count as a flap. The first message announces it, its recovery and the
// first return are told. After that return it waits an hour of health
// before it says "healthy again", and each later return of the same
// failure comes inside that hour: the incident stays open and says
// nothing more, not a new message, a page or a mention.
func keepsComingBack() scenario {
	return scenario{
		expect: expectation{
			Name: "e2-keeps-coming-back",
			Description: "A crash-looping Deployment recovers and " +
				"fails again five times in about four hours.",
			Root: "deployment/shop/mailer", Tier: "notify", MaxMessages: 8,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			w := mailerWorkload(c)
			cycleCrashes(c, w, 5)
			crashFor(c, w, recurringMessage, 6*time.Minute)
		},
	}
}

// returnWithNewCause: the same recurring failure, until the Deployment
// is rolled to an image that cannot be pulled. That is another failure,
// not another return: it is told as news, in the thread, as any new
// cause is.
func returnWithNewCause() scenario {
	return scenario{
		expect: expectation{
			Name: "e2-return-with-new-cause",
			Description: "A crash loop that keeps coming back is " +
				"rolled to an image that cannot be pulled.",
			Root: "deployment/shop/mailer", Tier: "notify", MaxMessages: 8,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			w := mailerWorkload(c)
			cycleCrashes(c, w, 3)
			pullMessage := "rpc error: code = NotFound desc = failed to " +
				"pull image \"registry.example.com/mailer:3\""
			c.update(w.pod(0, "n1", startedNow, waiting("ImagePullBackOff",
				pullMessage), notReady))
			w.setReady(0)
			c.update(w.objects())
			c.after(10 * time.Minute)
		},
	}
}

// maintenanceAfterTold: a crash-looping Deployment is announced, then
// someone annotates it as under maintenance, and it recovers. People
// were told about the failure, so they are told it is over, and that it
// was under maintenance by then.
func maintenanceAfterTold() scenario {
	return scenario{
		expect: expectation{
			Name: "e1-silenced-after-told-recovers",
			Description: "A crash-looping Deployment that was announced " +
				"is annotated as under maintenance, then recovers.",
			Root: "deployment/shop/mailer", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			w := mailerWorkload(c)
			crashFor(c, w, recurringMessage, 4*time.Minute)
			annotate(c, w, maintenanceKey, "true", false)
			c.after(3 * time.Minute)
			recoverFor(c, w, 5*time.Minute)
		},
	}
}
