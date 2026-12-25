package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// reportedFaultScenarios are look-alikes of a volume or node whose own
// report matches the pods' errors: the report is there and the words
// agree, but the cause is somewhere else.
func reportedFaultScenarios() []scenario {
	return []scenario{conntrackBesideDeadDatabase(),
		conntrackBesidePolicy(),
		volumeReportBesideFailingDisk()}
}

// conntrackBesideDeadDatabase: n2 drops packets now and then, and the
// apps that happen to run there are refused by a database that crashes
// on n1.
func conntrackBesideDeadDatabase() scenario {
	return scenario{
		expect: g2Exp("node-conntrack-full-beside-crashed-database",
			"A node reports a full connection tracking table while the "+
				"apps on it are refused by a database that crashes on "+
				"another node.",
			"deployment/shop/postgres", "notify", "node//n2",
			"node//n1").budget(3).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			db := c.deployment("shop", "postgres",
				"registry.example.com/postgres:16.4", 1)
			c.list(db.objects())
			c.list(db.pod(0, "n1"), clusterService(c, "shop", "postgres",
				5432), trafficSlice(c, "postgres", db.pod(0, "n1")))
			pool := nodePool(c, "shop", []string{"orders", "cart"},
				[]string{"n2"})
			c.after(2 * time.Minute)
			g2Event(c, last(c, c.node("n2", "zone-a")), "Node",
				"NetfilterConntrackFull", "nf_conntrack: table full, "+
					"dropping packet", "kernel-monitor", 3)
			refused := "dial tcp " + c.n("postgres") +
				":5432: connect: connection refused"
			for round := int32(1); round <= 6; round++ {
				c.update(db.pod(0, "n1", crashLoop(1, "Error",
					"FATAL: could not load server certificate file",
					round)))
				db.setReady(0)
				c.update(db.objects())
				c.update(trafficSlice(c, "postgres"))
				for _, w := range pool {
					c.update(w.pod(0, "n2", crashLoop(1, "Error", refused,
						round)))
					w.setReady(0)
					c.update(w.objects())
				}
				c.after(time.Minute)
			}
		},
	}
}

// conntrackBesidePolicy: a policy is created that leaves the orders pods
// out, so their calls to the database time out, while their node reports
// a few dropped packets.
func conntrackBesidePolicy() scenario {
	return scenario{
		expect: g2Exp("node-conntrack-full-beside-blocking-policy",
			"A new NetworkPolicy on the database pods leaves the orders "+
				"pods out and their calls time out; their node reports a "+
				"full connection tracking table too.",
			"networkpolicy/shop/db-ingress", "notify", "node//n2",
			"deployment/shop/postgres").budget(3).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			db := c.deployment("shop", "postgres",
				"registry.example.com/postgres:16", 1)
			c.list(db.objects())
			c.list(db.pod(0, "n1"), clusterService(c, "shop", "postgres",
				5432), trafficSlice(c, "postgres", db.pod(0, "n1")))
			orders := nodePool(c, "shop", []string{"orders"},
				[]string{"n2"})[0]
			c.after(5 * time.Minute)
			g2Event(c, last(c, c.node("n2", "zone-a")), "Node",
				"NetfilterConntrackFull", "nf_conntrack: table full, "+
					"dropping packet", "kernel-monitor", 3)
			c.create(dbIngressPolicy(c, db))
			c.after(20 * time.Second)
			message := "dial tcp " + c.n("postgres") + ":5432: i/o timeout"
			for round := int32(1); round <= 6; round++ {
				c.update(orders.pod(0, "n2", crashLoop(1, "Error", message,
					round)))
				orders.setReady(0)
				c.update(orders.objects())
				c.after(time.Minute)
			}
		},
	}
}

// volumeReportBesideFailingDisk: the disk of n1 fails, so every app that
// writes to it stops on input/output errors, and the volume of one of
// them is reported inaccessible for the same reason. That report is true,
// so the claim may have a digest line of its own.
func volumeReportBesideFailingDisk() scenario {
	const message = "write /var/lib/app/state.db: input/output error"
	return scenario{
		expect: g2Exp("volume-reported-inaccessible-on-failing-disk",
			"A node's disk fails: the apps on it crash on input/output "+
				"errors while their replicas on another node run, and one "+
				"app's volume is reported inaccessible too.",
			"node//n1", "notify", "deployment/shop/orders",
			"node//n2").budget(3).
			tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			claim := storageBoundClaim(c, "shop", "orders-data", "fast",
				"20Gi", "pv-orders")
			c.list(scheduleClass(c, "fast", "Immediate"),
				storageVolume(c, claim, "pv-orders"), claim)
			orders := c.deployment("shop", "orders",
				"registry.example.com/orders:1.0", 1)
			storageMount(orders, claim.Name)
			c.list(orders.objects())
			c.list(orders.pod(0, "n1"))
			pool := nodePool(c, "shop", []string{"cart", "search",
				"service-b"}, []string{"n1", "n2"})
			c.after(5 * time.Minute)
			g2NodeCondition(c, "n1", "ReadonlyFilesystem",
				corev1.ConditionTrue, "FilesystemIsReadOnly",
				"Remounting filesystem read-only: Buffer I/O error on "+
					"dev nvme0n1")
			c.after(time.Minute)
			g2Event(c, claim, "PersistentVolumeClaim", "VolumeConditionAbnormal",
				"Volume pv-orders is not accessible: the backend reports "+
					"Inaccessible", "external-health-monitor", 5)
			for round := int32(1); round <= 6; round++ {
				c.update(orders.pod(0, "n1", crashLoop(1, "Error", message,
					round)))
				orders.setReady(0)
				c.update(orders.objects())
				for _, w := range pool {
					c.update(w.pod(0, "n1", crashLoop(1, "Error", message,
						round)))
					w.setReady(1)
					c.update(w.objects())
				}
				c.after(time.Minute)
			}
		},
	}
}
