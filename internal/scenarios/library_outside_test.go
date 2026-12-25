package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// outsideScenarios are causes no Kubernetes object stands for: a service
// of another company, a managed database, the cluster's way out.
func outsideScenarios() []scenario {
	return []scenario{
		paymentProviderErrs(), databaseStopsForItsOnlyCaller(),
		onlyCallerJustReleased(), egressDown(), threeHostsOneRefuses(),
	}
}

const paymentErrs = "error: POST https://api.payments.example.net/v1/" +
	"charges returned 503 Service Unavailable"

// paymentProviderErrs: the payment provider answers 503. Two services
// that call it stay Ready and only their logs say so.
func paymentProviderErrs() scenario {
	return scenario{
		expect: expectation{
			Name: "payment-provider-answers-503",
			Description: "A payment provider outside the cluster answers " +
				"503; the two services that call it stay Ready and log it.",
			Root: "external-endpoint//api.payments.example.net",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/checkout",
				"deployment/shop/billing", "node//s1", "node//s2"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("s1", "zone-a"), c.node("s2", "zone-b"))
			var ids []inventory.EntityID
			for _, app := range []string{"shop/checkout", "shop/billing"} {
				w := sharedErrorApp(c, app)
				ids = append(ids, inventory.CoreID(kube.KindDeployment,
					"shop", w.deployment.Name))
			}
			sharedErrorApp(c, "shop/catalog")
			logTogether(c, ids, 4, "info: request received")
			logTogether(c, ids, 8, paymentErrs)
		},
	}
}

// logTogether samples n windows of every workload, each with line five
// times, after four quiet ones when line is an error.
func logTogether(
	c *cluster, ids []inventory.EntityID, n int, line string,
) {
	quiet := []string{"info: request received"}
	var sampled [][]string
	if line != quiet[0] {
		sampled = [][]string{quiet, quiet, quiet, quiet}
	}
	for range n {
		sampled = append(sampled,
			[]string{quiet[0], line, line, line, line, line})
		for _, id := range ids {
			c.emit(kube.LogSampleObservation(id, c.now, sampled))
		}
		c.after(2 * time.Minute)
	}
}

// databaseStopsForItsOnlyCaller: the reporting job's database refuses it
// after an hour of working, with nothing changed. It is the only caller,
// yet its own address and credentials are past doubt.
func databaseStopsForItsOnlyCaller() scenario {
	return scenario{
		expect: expectation{
			Name: "external-database-stops-for-its-only-caller",
			Description: "The database outside the cluster refuses its " +
				"only caller, which had used it for an hour unchanged.",
			Root: "external-endpoint//" + sharedDatabase, Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"deployment/reports/builder",
				"node//s1", "node//s2"},
		},
		build: func(c *cluster) {
			c.list(c.node("s1", "zone-a"), c.node("s2", "zone-b"))
			builder := sharedErrorApp(c, "reports/builder")
			sharedErrorApp(c, "reports/viewer")
			c.after(time.Hour)
			sharedErrorCrash(c, []*workload{builder}, func(int) string {
				return databaseRefused
			})
		},
	}
}

// onlyCallerJustReleased is its look-alike: the caller got a new image
// just before, so its own release is the better cause.
func onlyCallerJustReleased() scenario {
	return scenario{
		expect: expectation{
			Name: "external-database-refuses-a-new-release",
			Description: "The only caller of a database outside the " +
				"cluster is refused right after its own release.",
			Root: "deployment/reports/builder", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"external-endpoint//" + sharedDatabase,
				"node//s1", "node//s2"},
		},
		build: func(c *cluster) {
			c.list(c.node("s1", "zone-a"), c.node("s2", "zone-b"))
			builder := sharedErrorApp(c, "reports/builder")
			sharedErrorApp(c, "reports/viewer")
			c.after(time.Hour)
			old := []*corev1.Pod{builder.pod(0, "s1"), builder.pod(1, "s2")}
			rs := builder.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Image = "registry.example.com/builder:2.5"
			})
			c.update(builder.deployment)
			c.create(rs)
			c.create(builder.pod(0, "s1", startedNow, notReady),
				builder.pod(1, "s2", startedNow, notReady))
			c.remove(old[0], old[1])
			c.after(20 * time.Second)
			sharedErrorCrash(c, []*workload{builder}, func(int) string {
				return databaseRefused
			})
		},
	}
}

// outsideHosts are three services of different companies.
var outsideHosts = []string{"api.payments.example.net:443",
	"smtp.mailer.example:587", "maps.geo.example:443"}

// egressDown: the NAT gateway fails. Three services, each calling its own
// provider, time out together on both nodes.
func egressDown() scenario {
	return scenario{
		expect: expectation{
			Name: "calls-out-of-the-cluster-time-out",
			Description: "Three services that call three different " +
				"providers time out together: nothing leaves the cluster.",
			Root: "cluster-egress//cluster-egress", Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{"deployment/shop/checkout",
				"deployment/shop/mailer", "deployment/shop/maps",
				"node//s1", "node//s2"},
		},
		build: func(c *cluster) {
			pool := outsideCallers(c)
			sharedErrorCrash(c, pool, func(i int) string {
				return "dial tcp " + outsideHosts[i] + ": i/o timeout"
			})
		},
	}
}

func outsideCallers(c *cluster) []*workload {
	c.list(c.node("s1", "zone-a"), c.node("s2", "zone-b"))
	var pool []*workload
	for _, app := range []string{"shop/checkout", "shop/mailer",
		"shop/maps"} {
		pool = append(pool, sharedErrorApp(c, app))
	}
	c.after(3 * time.Minute)
	return pool
}

// threeHostsOneRefuses is its look-alike: one provider answers the
// connection with a refusal, so calls do leave the cluster.
func threeHostsOneRefuses() scenario {
	return scenario{
		expect: expectation{
			Name: "outside-hosts-fail-but-one-refuses",
			Description: "Three services fail on three providers; one is " +
				"refused, so the way out of the cluster works.",
			Root: "deployment/shop/checkout", Tier: "notify",
			MaxMessages: 4,
			MustNotBlame: []string{"cluster-egress//cluster-egress",
				"node//s1", "node//s2"},
		},
		build: func(c *cluster) {
			pool := outsideCallers(c)
			sharedErrorCrash(c, pool, func(i int) string {
				if i == 0 {
					return "dial tcp " + outsideHosts[i] +
						": connect: connection refused"
				}
				return "dial tcp " + outsideHosts[i] + ": i/o timeout"
			})
		},
	}
}
