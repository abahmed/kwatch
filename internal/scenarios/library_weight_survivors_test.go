package scenarios

import (
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// weightSurvivorScenarios decide on weights of the solver that no other
// scenario depends on. Each fails when its weight is moved: the two
// shared-node pairs hold SharedFactorMinShare from both sides (0.5 to 0.8
// breaks the first, 0.5 to 0.3 the second), the two co-onset pairs hold
// CoOnsetWindow (30s to 5s breaks the first, to 60s the second), and the
// blast-overlap scenario holds BlastOverlapWeight (0.1 to 0).
func weightSurvivorScenarios() []scenario {
	return []scenario{
		weightSharedNodeSixtyPercent(), weightSharedNodeMinority(),
		weightCoOnsetTwentySeconds(), weightCoOnsetFortyFiveSeconds(),
		weightBlastOverlapForty(),
	}
}

// weightNodeCast lists node n1 with failing pods of three Deployments
// and calm Deployments on it, and the same Deployments' healthy
// replicas on n2. It returns the failing three.
func weightNodeCast(c *cluster, names []string, healthy int) []*workload {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	pool := nodePool(c, "shop", names, []string{"n1", "n2"})
	for i := range healthy {
		w := c.deployment("shop", fmt.Sprintf("calm-%d", i),
			"registry.example.com/calm:2", 1)
		c.list(w.objects())
		c.list(w.pod(0, "n1"))
	}
	return pool
}

// weightCrashRounds crash-loops the n1 replica of each workload with its
// own error, gap apart, five times over.
func weightCrashRounds(
	c *cluster, pool []*workload, errs []string, gap time.Duration,
) {
	for restarts := int32(1); restarts <= 5; restarts++ {
		for i, w := range pool {
			c.update(w.pod(0, "n1", crashLoop(1, "Error", errs[i],
				restarts)))
			w.setReady(1)
			c.update(w.objects())
			c.after(gap)
		}
		c.after(20 * time.Second)
	}
}

var weightSameErrors = []string{
	"fatal: orders worker lost its socket",
	"fatal: service-b worker lost its socket",
	"fatal: cart worker lost its socket",
}

// weightSharedNodeSixtyPercent: three Deployments crash-loop their n1
// replicas within a minute, with generic errors. Two calm pods run on
// n1 as well: three of five pods on the node fail, sixty percent, which
// is enough for the node to be suspected.
func weightSharedNodeSixtyPercent() scenario {
	return scenario{
		expect: expectation{
			Name: "shared-node-three-of-five-pods-fail",
			Description: "Three Deployments crash-loop their replicas " +
				"on a healthy node that also runs two calm pods; " +
				"sixty percent of the node's pods fail.",
			Root: "node//n1", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/orders",
				"deployment/shop/service-b", "deployment/shop/cart",
				"zone//zone-a"},
		},
		build: func(c *cluster) {
			pool := weightNodeCast(c,
				[]string{"orders", "service-b", "cart"}, 2)
			c.after(2 * time.Minute)
			weightCrashRounds(c, pool, weightSameErrors, 20*time.Second)
		},
	}
}

// weightSharedNodeMinority: the same three crash loops, but the node
// runs five calm pods as well: three of eight fail, under half. Most of
// the node works, so it is not what breaks the three; each is its own.
func weightSharedNodeMinority() scenario {
	return scenario{
		expect: expectation{
			Name: "shared-node-three-of-eight-pods-fail",
			Description: "Three Deployments crash-loop their replicas " +
				"on a node that also runs five calm pods; under half " +
				"of the node's pods fail.",
			Root: "deployment/shop/orders",
			OtherRoots: []string{"deployment/shop/service-b",
				"deployment/shop/cart"},
			Tier: "notify", MaxMessages: 4,
			MustNotBlame: []string{"node//n1", "zone//zone-a"},
		},
		build: func(c *cluster) {
			pool := weightNodeCast(c,
				[]string{"orders", "service-b", "cart"}, 5)
			c.after(2 * time.Minute)
			weightCrashRounds(c, pool, weightSameErrors, 20*time.Second)
		},
	}
}

// weightCoOnsetTwentySeconds: orders and cart crash-loop their n1
// replicas twenty seconds apart, with different errors; their replicas
// on n2 are healthy. Twenty seconds is one moment for a shared cause.
func weightCoOnsetTwentySeconds() scenario {
	names := []string{"orders", "cart"}
	return scenario{
		expect: expectation{
			Name: "co-onset-pair-twenty-seconds-apart",
			Description: "Two Deployments crash-loop their replicas on " +
				"one healthy node twenty seconds apart; replicas " +
				"elsewhere are fine.",
			Root: "node//n1", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/orders",
				"deployment/shop/cart", "zone//zone-a"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			pool := nodePool(c, "shop", names, []string{"n1", "n2"})
			c.after(2 * time.Minute)
			pairCrash(c, pool, names, []string{"n1", "n1"},
				20*time.Second)
		},
	}
}

// weightCoOnsetFortyFiveSeconds: the same pair forty-five seconds apart.
// That is two moments, not one: no node is suspected.
func weightCoOnsetFortyFiveSeconds() scenario {
	s := weightCoOnsetTwentySeconds()
	s.expect.Name = "co-onset-pair-forty-five-seconds-apart"
	s.expect.Description = "Two Deployments crash-loop their replicas " +
		"on one healthy node forty-five seconds apart; the node is " +
		"not suspected."
	s.expect.Root = "deployment/shop/orders"
	s.expect.OtherRoots = []string{"deployment/shop/cart"}
	s.expect.MaxMessages = 4
	s.expect.MustNotBlame = []string{"node//n1", "zone//zone-a"}
	names := []string{"orders", "cart"}
	s.build = func(c *cluster) {
		c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
		pool := nodePool(c, "shop", names, []string{"n1", "n2"})
		c.after(2 * time.Minute)
		pairCrash(c, pool, names, []string{"n1", "n1"},
			45*time.Second)
	}
	return s
}

// weightBlastOverlapForty: two ConfigMaps are edited twenty seconds
// apart and five pods of three Deployments crash with an error that
// names nothing. shared-defaults is read by all five, orders-tuning by
// two, both across the same number of workloads. The name orders-tuning
// sorts first, so only how many failing pods read it separates them.
func weightBlastOverlapForty() scenario {
	return scenario{
		expect: expectation{
			Name: "change-blast-overlap-two-of-five-pods",
			Description: "Two ConfigMaps are edited within twenty " +
				"seconds; every failing pod reads one and two of five " +
				"read the other.",
			Root: "configmap/shop/shared-defaults", Tier: "notify",
			MaxMessages: 4,
			MustNotBlame: []string{"configmap/shop/orders-tuning",
				"deployment/shop/orders", "deployment/shop/batch",
				"deployment/shop/reports", "node//n1"},
		},
		build: buildWeightBlast,
	}
}

func buildWeightBlast(c *cluster) {
	defaults := configMap(c, "shop", "shared-defaults",
		map[string]string{"app.yaml": "pool: 10"})
	tuning := configMap(c, "shop", "orders-tuning",
		map[string]string{"tuning.yaml": "batch: 50"})
	c.list(c.node("n1", "zone-a"), defaults, tuning)
	both := []corev1.Volume{configVolume("defaults", defaults.Name),
		configVolume("tuning", tuning.Name)}
	reads := map[string][]corev1.Volume{
		"orders":  {configVolume("defaults", defaults.Name)},
		"batch":   both,
		"reports": both,
	}
	var pool []*workload
	for _, name := range []string{"orders", "batch", "reports"} {
		replicas := int32(1)
		if name == "orders" {
			replicas = 3
		}
		w := c.deployment("shop", name,
			"registry.example.com/"+name+":5", replicas)
		configTemplate(w, func(spec *corev1.PodSpec) {
			spec.Volumes = reads[name]
		})
		c.list(w.objects())
		for i := range int(replicas) {
			c.list(w.pod(i, "n1"))
		}
		pool = append(pool, w)
	}
	c.after(90 * time.Second)
	editedTuning := last(c, tuning)
	editedTuning.Data["tuning.yaml"] = "batch: 75"
	c.update(editedTuning)
	c.after(20 * time.Second)
	editedDefaults := last(c, defaults)
	editedDefaults.Data["app.yaml"] = "pool: 0"
	c.update(editedDefaults)
	c.after(30 * time.Second)
	weightBlastCrash(c, pool)
}

func weightBlastCrash(c *cluster, pool []*workload) {
	for _, restarts := range []int32{2, 4} {
		for _, w := range pool {
			for i := range int(*w.deployment.Spec.Replicas) {
				c.update(w.pod(i, "n1",
					crashLoop(1, "Error", "exit status 1", restarts)))
			}
			w.setReady(0)
			c.update(w.deployment, w.replicaSet)
		}
		c.after(2 * time.Minute)
	}
}
