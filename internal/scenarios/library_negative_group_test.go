package scenarios

import (
	"time"
)

// negativeGroupScenarios hold look-alikes of a zone or a node pool that
// fails as a whole.
func negativeGroupScenarios() []scenario {
	return []scenario{negZoneOneNodeLost(), negPoolOneNodeLost()}
}

// negZoneOneNodeLost: three workloads have a replica on every node of
// three zones. One node of zone-b stops reporting, so the zone-b replica
// of each goes unready, while the other zone-b node and its replicas
// serve. One node explains it; the zone is not failing.
func negZoneOneNodeLost() scenario {
	return scenario{
		expect: expectation{
			Name: "zone-one-of-two-nodes-lost-replicas-split",
			Description: "One of the two nodes of zone-b stops " +
				"reporting; the replicas of three workloads on it go " +
				"unready while those on the zone's other node serve.",
			Root: "node//n3", Tier: "page", MaxMessages: 3,
			MustNotBlame: []string{"zone//zone-b", "node//n4",
				"deployment/shop/api"},
			Tail: duration(10 * time.Minute),
		},
		build: buildNegZoneOneNode,
	}
}

func buildNegZoneOneNode(c *cluster) {
	g18Zones(c)
	place := []string{"n1", "n2", "n3", "n4", "n5", "n6"}
	var apps []*workload
	for _, name := range []string{"api", "web", "cart"} {
		apps = append(apps, g18Deploy(c, "shop", name, place, nil))
	}
	c.after(5 * time.Minute)
	nodeLose(c, last(c, g18Node(c, "n3", "zone-b", "pool-a")))
	c.after(40 * time.Second)
	for _, w := range apps {
		c.update(w.pod(2, "n3", notReady))
		g10Settle(c, w, 5)
	}
	c.after(5 * time.Minute)
}

// negPoolOneNodeLost: three workloads have a replica on every node of two
// pools. One node of pool-b stops reporting, so the pool-b replica of
// each goes unready while the pool's other nodes serve. One node explains
// it; the pool is not failing.
func negPoolOneNodeLost() scenario {
	return scenario{
		expect: expectation{
			Name: "pool-one-of-two-nodes-lost-replicas-split",
			Description: "One of the two nodes of pool-b stops " +
				"reporting; the replicas of three workloads on it go " +
				"unready while those on the pool's other nodes serve.",
			Root: "node//n3", Tier: "page", MaxMessages: 3,
			MustNotBlame: []string{"nodepool//pool-b", "node//n4",
				"deployment/shop/api"},
			Tail: duration(10 * time.Minute),
		},
		build: buildNegPoolOneNode,
	}
}

func buildNegPoolOneNode(c *cluster) {
	for i := 1; i <= 6; i++ {
		c.list(g18Node(c, "n"+itoa(i), "zone-a",
			"pool-"+string(rune('a'+(i-1)/2))))
	}
	place := []string{"n1", "n2", "n3", "n4", "n5", "n6"}
	var apps []*workload
	for _, name := range []string{"api", "web", "cart"} {
		apps = append(apps, g18Deploy(c, "shop", name, place, nil))
	}
	c.after(5 * time.Minute)
	nodeLose(c, last(c, g18Node(c, "n3", "zone-a", "pool-b")))
	c.after(40 * time.Second)
	for _, w := range apps {
		c.update(w.pod(2, "n3", notReady))
		g10Settle(c, w, 5)
	}
	c.after(5 * time.Minute)
}
