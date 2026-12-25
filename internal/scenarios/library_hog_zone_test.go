package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// hogBesideHealthyZone: the story of gap4bHogMovesNodes in a cluster with
// a healthy second zone, watched for hours. All nodes of zone-a fail and
// zone-b works, which looks like a zone outage; the workload that ran the
// nodes out of memory one after the other is still the cause.
func hogBesideHealthyZone() scenario {
	return scenario{
		expect: g2Exp("memory-hog-takes-down-one-zone",
			"One workload without memory limits takes down every node "+
				"of a zone in turn while another zone is healthy; hours "+
				"later the nodes are still down.",
			"deployment/batch/ingest", "page", "node//n1", "node//n2",
			"node//n3", "zone//zone-a", "zone//zone-b").
			budget(6).tail(3 * time.Hour),
		build: func(c *cluster) {
			c.list(c.node("b1", "zone-b"), c.node("b2", "zone-b"))
			hogMovesNodes(c)
		},
	}
}

func hogMovesNodes(c *cluster) {
	names := []string{"n1", "n2", "n3"}
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"),
		c.node("n3", "zone-a"))
	pool := nodePool(c, "shop",
		[]string{"orders", "service-b", "cart"}, names)
	hog := c.deployment("batch", "ingest",
		"registry.example.com/ingest:9", 1)
	c.list(hog.objects())
	c.after(2 * time.Minute)
	for i, name := range names {
		c.create(hog.pod(i, name, startedNow))
		c.after(2 * time.Minute)
		node := g2NodeCondition(c, name, corev1.NodeMemoryPressure,
			corev1.ConditionTrue, "KubeletHasInsufficientMemory",
			"kubelet has insufficient memory available")
		g2Event(c, node, "Node", "SystemOOM", "System OOM "+
			"encountered, victim process: ingest, pid: 4121",
			"kubelet", 1)
		nodeLose(c, node)
		c.after(30 * time.Second)
		for _, w := range pool {
			c.update(w.pod(i, name, notReady))
			w.setReady(2)
			c.update(w.objects())
		}
		c.after(time.Minute)
		c.remove(hog.pod(i, name))
	}
	c.after(5 * time.Minute)
}
