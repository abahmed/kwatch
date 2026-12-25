package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// chaosScenarios are faults a chaos tool injects on purpose: its object
// is the cause while it acts, and only of what it acts on.
func chaosScenarios() []scenario {
	return []scenario{chaosDelaysCalledService(), chaosBreaksPod(),
		chaosElsewhere()}
}

// experiment is a Chaos Mesh object that acts on pods.
func experiment(
	c *cluster, kind, name string, pods ...*corev1.Pod,
) *unstructured.Unstructured {
	var records []any
	for _, pod := range pods {
		records = append(records, map[string]any{
			"id": pod.Namespace + "/" + pod.Name, "phase": "Injected",
			"selectorKey": "."})
	}
	meta := clusterMeta(c, "shop", name, "experiment")
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "chaos-mesh.org/v1alpha1", "kind": kind,
		"status": map[string]any{"experiment": map[string]any{
			"desiredPhase": "Run", "containerRecords": records}},
	}}
	u.SetName(meta.Name)
	u.SetNamespace(meta.Namespace)
	u.SetUID(meta.UID)
	u.SetGeneration(1)
	u.SetCreationTimestamp(metav1.NewTime(c.now))
	return u
}

const storeTimesOut = "error: GET http://store:8080/ failed: " +
	"connection timed out"

// chaosDelaysCalledService: the store is Ready but its answers are
// delayed past the timeout of the cart, which logs it.
func chaosDelaysCalledService() scenario {
	return scenario{
		expect: expectation{
			Name: "chaos-experiment-delays-called-service",
			Description: "A chaos experiment delays the network of the " +
				"store; the cart stays Ready and logs timeouts.",
			Root: "networkchaos.chaos-mesh.org/shop/store-delay",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/store",
				"deployment/shop/cart", "node//n1", "node//n2"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			front, back, sampled := itbenchShop(c, "cart", "store", 8080)
			c.create(experiment(c, "NetworkChaos", "store-delay",
				back.pod(0, "n2")))
			c.after(20 * time.Second)
			failingWindows(c, deploymentID(front), sampled, 8,
				storeTimesOut)
		},
	}
}

// chaosBreaksPod: the experiment keeps the pod itself from running.
func chaosBreaksPod() scenario {
	return scenario{
		expect: expectation{
			Name: "chaos-experiment-breaks-pod",
			Description: "A chaos experiment makes the only pod of the " +
				"mailer fail.",
			Root: "podchaos.chaos-mesh.org/shop/mailer-down",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/mailer", "node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			mailer := c.deployment("shop", "mailer",
				"registry.example.com/mailer:2", 1)
			c.list(mailer.objects())
			c.list(mailer.pod(0, "n1"))
			c.after(time.Hour)
			c.create(experiment(c, "PodChaos", "mailer-down",
				mailer.pod(0, "n1")))
			c.after(5 * time.Second)
			for restarts := range int32(4) {
				c.update(mailer.pod(0, "n1", crashLoop(1, "Error",
					"", restarts+1)))
				c.after(time.Minute)
			}
		},
	}
}

// chaosElsewhere is their look-alike: the experiment acts on a pod nobody
// failing calls, so the caller's own release stays the cause.
func chaosElsewhere() scenario {
	return scenario{
		expect: expectation{
			Name: "chaos-experiment-on-unrelated-pod",
			Description: "A release points the cart at a wrong port while " +
				"a chaos experiment acts on an unrelated pod.",
			Root: "deployment/shop/cart", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{
				"networkchaos.chaos-mesh.org/shop/search-delay",
				"deployment/shop/store", "node//n1", "node//n2"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			front, _, sampled := itbenchShop(c, "cart", "store", 8080)
			search := c.deployment("shop", "search",
				"registry.example.com/search:1", 1)
			c.list(search.objects())
			c.list(search.pod(0, "n2"))
			c.create(experiment(c, "NetworkChaos", "search-delay",
				search.pod(0, "n2")))
			old := front.pod(0, "n1")
			rs := front.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Env[0].Value = c.n("store") + ":9999"
			})
			c.update(front.deployment)
			c.create(rs)
			c.create(front.pod(0, "n1", startedNow))
			c.remove(old)
			c.after(20 * time.Second)
			failingWindows(c, deploymentID(front), sampled, 8,
				"error: GET http://store:9999/ failed: dial tcp "+
					"10.96.40.7:9999: connect: connection refused")
		},
	}
}
