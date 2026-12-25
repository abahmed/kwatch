package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// metricEvidenceScenarios carry what the metrics backend measured as
// notes of the metrics source, the way a live run records them, so the
// replay reads the same samples the engine did.
func metricEvidenceScenarios() []scenario {
	return []scenario{
		backendSaturated("called-backend-saturated-throttled",
			metricSample{kube.SignalThrottle, kube.MetricSaturated, 0.71,
				0.02}),
		backendSaturated("called-database-connections-saturated",
			metricSample{kube.SignalConnections, kube.MetricSaturated, 0.98,
				0.35}),
		policyBlocksNoisyBackend(),
		policyBlocksBusyBackend(),
		backendFailingMemoryNearLimit(),
		databaseWaitsForDisk(), policyBlocksOnceBusyBackend(),
	}
}

// metricSample is one signal of a workload as the metrics backend
// summarised it: the peak in the incident window and the baseline's.
type metricSample struct {
	signal string
	state  kube.MetricState
	peak   float64
	base   float64
}

// noteMetric records sample about the Deployment at the cluster's time.
func noteMetric(c *cluster, namespace, name string, s metricSample) {
	id := inventory.CoreID(kube.KindDeployment, namespace, c.n(name))
	c.emit(kube.MetricEvidenceNote(id, kube.MetricEvidence{
		Signal: s.signal, State: s.state, Peak: s.peak, Base: s.base,
		At: c.now.UTC()}))
}

const ledgerTimeout = "ledger client: dial tcp ledger:9000: i/o timeout"

// ledgerCallers lists Deployment ledger with two ready pods behind its
// Service and the orders pods that call it by name.
func ledgerCallers(c *cluster) (ledger, orders *workload) {
	c.list(c.node("n1", "zone-a"))
	ledger = c.deployment("shop", "ledger",
		"registry.example.com/ledger:3", 2)
	c.list(ledger.objects())
	pods := []*corev1.Pod{ledger.pod(0, "n1"), ledger.pod(1, "n1")}
	c.list(pods[0], pods[1], clusterService(c, "shop", "ledger", 9000),
		trafficSlice(c, "ledger", pods...))
	orders = c.deployment("shop", "orders",
		"registry.example.com/orders:8", 2)
	configTemplate(orders, func(spec *corev1.PodSpec) {
		spec.Containers[0].Env = []corev1.EnvVar{{
			Name: "LEDGER_ADDR", Value: c.n("ledger") + ":9000",
		}}
	})
	c.list(orders.objects())
	c.list(orders.pod(0, "n1"), orders.pod(1, "n1"))
	return ledger, orders
}

// ordersTimeOut crashes the orders pods on the ledger timeout. The
// investigation of the incident runs seconds after it opens, so noted,
// when set, records what it read right after the first round.
func ordersTimeOut(c *cluster, orders *workload, noted func()) {
	for restarts := int32(1); restarts <= 5; restarts++ {
		for replica := range 2 {
			c.update(orders.pod(replica, "n1", crashLoop(1, "Error",
				ledgerTimeout, restarts)))
		}
		orders.setReady(0)
		c.update(orders.objects())
		if restarts == 1 && noted != nil {
			c.after(5 * time.Second)
			noted()
		}
		c.after(45 * time.Second)
	}
}

// backendSaturated: both ledger pods stay running and ready, so nothing
// is failing on the backend, while the orders pods that call it by name
// time out. The metrics backend says the ledger saturated in the window
// and not before: it is the root, and only metrics can say so.
func backendSaturated(name string, sample metricSample) scenario {
	return scenario{
		expect: expectation{
			Name: name,
			Description: "A called Service's pods stay ready while its " +
				"callers time out and the metrics backend shows the " +
				"workload saturated for the first time.",
			Root: "deployment/shop/ledger", Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"deployment/shop/orders", "node//n1"},
		},
		build: func(c *cluster) {
			_, orders := ledgerCallers(c)
			c.after(10 * time.Minute)
			ordersTimeOut(c, orders, func() {
				noteMetric(c, "shop", "ledger", sample)
			})
			c.after(time.Minute)
		},
	}
}

// policyBlocksNoisyBackend is the look-alike of backendSaturated: the
// ledger's CPU throttling is as high in the window as it was for the
// hours before it (the workload is throttled all day and serves fine),
// and a default-deny policy is what times the orders pods out. The
// noisy signal is no evidence against the policy and none for the
// ledger.
func policyBlocksNoisyBackend() scenario {
	return scenario{
		expect: expectation{
			Name: "networkpolicy-blocks-noisy-throttled-backend",
			Description: "A default-deny policy times out calls to a " +
				"Service whose workload is always CPU throttled.",
			Root: "networkpolicy/shop/deny-all", Tier: "notify",
			MaxMessages:  3,
			MustNotBlame: []string{"deployment/shop/ledger", "node//n1"},
		},
		build: func(c *cluster) {
			_, orders := ledgerCallers(c)
			c.after(5 * time.Minute)
			c.create(denyAllPolicy(c))
			c.after(20 * time.Second)
			ordersTimeOut(c, orders, func() {
				noteMetric(c, "shop", "ledger", metricSample{
					kube.SignalThrottle, kube.MetricNoisy, 0.66, 0.64})
			})
			c.after(time.Minute)
		},
	}
}

// backendFailingMemoryNearLimit: the ledger's pods crash and the
// callers fail on it; the metrics add that its memory sat at the limit
// in the window. The cause is the one the pods' failure already gave;
// the metric corroborates it.
func backendFailingMemoryNearLimit() scenario {
	return scenario{
		expect: expectation{
			Name: "called-backend-failing-memory-near-limit",
			Description: "A called Service's pods crash and its callers " +
				"fail while its memory use reached the limit.",
			Root: "deployment/shop/ledger", Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"deployment/shop/orders", "node//n1"},
		},
		build: func(c *cluster) {
			ledger, orders := ledgerCallers(c)
			c.after(10 * time.Minute)
			for restarts := int32(1); restarts <= 5; restarts++ {
				for replica := range 2 {
					c.update(ledger.pod(replica, "n1", crashLoop(1,
						"Error", "FATAL: cannot allocate memory",
						restarts)))
					c.update(orders.pod(replica, "n1", crashLoop(1,
						"Error", ledgerTimeout, restarts)))
				}
				ledger.setReady(0)
				orders.setReady(0)
				c.update(ledger.objects())
				c.update(orders.objects())
				c.update(trafficUnreadySlice(c, "ledger",
					ledger.pod(0, "n1"), ledger.pod(1, "n1")))
				if restarts == 1 {
					c.after(5 * time.Second)
					noteMetric(c, "shop", "ledger", metricSample{
						kube.SignalMemory, kube.MetricSaturated, 0.97,
						0.58})
				}
				c.after(45 * time.Second)
			}
			c.after(time.Minute)
		},
	}
}

// policyBlocksBusyBackend: the ledger really is busier than before (its
// CPU throttling rose), but a default-deny policy created a moment
// earlier is what times the orders pods out. Saturation is a candidate
// here and must lose to the policy: a busy backend is not the cause of
// a call that never reaches it.
func policyBlocksBusyBackend() scenario {
	return scenario{
		expect: expectation{
			Name: "networkpolicy-blocks-busy-backend",
			Description: "A default-deny policy times out calls to a " +
				"Service whose workload is somewhat busier than usual.",
			Root: "networkpolicy/shop/deny-all", Tier: "notify",
			MaxMessages:  3,
			MustNotBlame: []string{"deployment/shop/ledger", "node//n1"},
		},
		build: func(c *cluster) {
			_, orders := ledgerCallers(c)
			c.after(5 * time.Minute)
			c.create(denyAllPolicy(c))
			c.after(20 * time.Second)
			ordersTimeOut(c, orders, func() {
				noteMetric(c, "shop", "ledger", metricSample{
					kube.SignalThrottle, kube.MetricSaturated, 0.3, 0.05})
			})
			c.after(time.Minute)
		},
	}
}
