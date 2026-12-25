package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// databaseWaitsForDisk: the ledger pods stay ready and nothing reports a
// failure, but the kubelet measures that they began to wait for the disk
// two minutes before the callers time out. No metrics backend is needed.
func databaseWaitsForDisk() scenario {
	return scenario{
		expect: expectation{
			Name: "called-database-waits-for-disk",
			Description: "A called Service's pods stay ready while the " +
				"kubelet reports that they wait for the disk; their " +
				"callers time out.",
			Root: "deployment/shop/ledger", Tier: "notify", MaxMessages: 1,
			MustNotBlame: []string{"deployment/shop/orders", "node//n1"},
		},
		build: func(c *cluster) {
			_, orders := ledgerCallers(c)
			c.after(10 * time.Minute)
			slow := metricSample{kube.SignalDiskWait, kube.MetricSaturated,
				0.92, 0.04}
			noteMetric(c, "shop", "ledger", slow)
			c.after(time.Minute)
			noteMetric(c, "shop", "ledger", slow)
			c.after(time.Minute)
			ordersTimeOut(c, orders, nil)
			c.after(time.Minute)
		},
	}
}

// policyBlocksOnceBusyBackend is its look-alike: the ledger waited for the
// disk an hour ago and works since. A deny policy cuts the callers off.
func policyBlocksOnceBusyBackend() scenario {
	return scenario{
		expect: expectation{
			Name: "networkpolicy-blocks-backend-slow-an-hour-ago",
			Description: "A default-deny policy times out calls to a " +
				"Service whose workload was slow an hour earlier.",
			Root: "networkpolicy/shop/deny-all", Tier: "notify",
			MaxMessages:  1,
			MustNotBlame: []string{"deployment/shop/ledger", "node//n1"},
		},
		build: func(c *cluster) {
			_, orders := ledgerCallers(c)
			c.after(5 * time.Minute)
			noteMetric(c, "shop", "ledger", metricSample{
				kube.SignalDiskWait, kube.MetricSaturated, 0.92, 0.04})
			c.after(time.Hour)
			c.create(denyAllPolicy(c))
			c.after(20 * time.Second)
			ordersTimeOut(c, orders, nil)
			c.after(time.Minute)
		},
	}
}
