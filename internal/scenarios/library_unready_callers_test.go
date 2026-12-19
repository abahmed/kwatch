package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// readinessTimeout is the kubelet's message for a readiness check that
// waited on the app until its deadline.
const readinessTimeout = "Readiness probe failed: Get \"http://10.244.1.9:" +
	"8080/ready\": context deadline exceeded"

// unreadyCallerScenarios are workloads that stay up but turn unready
// when a dependency outside the cluster stops answering.
func unreadyCallerScenarios() []scenario {
	return append([]scenario{dependencyDownCallersUnready()},
		unreadyCallerLookalikeScenarios()...)
}

// dependencyDownCallersUnready: the orders API's database stops answering
// kwatch's probe, and the API keeps running but its replicas take turns
// being unready: a readiness check that waits on the database times out,
// the next one gets through. No pod stays unready long enough to fail on
// its own; the Deployment, never fully ready, joins the database's
// incident.
func dependencyDownCallersUnready() scenario {
	return scenario{
		expect: expectation{
			Name: "dependency-down-callers-unready",
			Description: "The database a Deployment's environment names " +
				"stops answering kwatch's probe, and the Deployment's " +
				"pods keep running and take turns being unready.",
			Root: "external-endpoint//" + ordersDatabase, Tier: "notify",
			MaxMessages: 2, Tail: duration(2 * time.Minute),
			MustNotBlame: []string{"deployment/orders/api", "node//n1"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			api := dependencyApp(c)
			c.after(time.Minute)
			db := inventory.CoreID(kube.KindExternalEndpoint, "",
				ordersDatabase)
			for round := int32(1); round <= 10; round++ {
				c.probe(db, "dial tcp: i/o timeout")
				// One replica waits on the database while the other
				// got through: readiness turns, the Deployment stays
				// short.
				unready := int(round % 2)
				pod := api.pod(unready, "n1", notReady)
				c.update(pod, api.pod(1-unready, "n1"))
				c.warn(c.warningEvent(pod, "Pod", "Unhealthy",
					readinessTimeout, "kubelet", round))
				api.setReady(1)
				c.update(api.objects())
				c.after(time.Minute)
			}
		},
	}
}
