package scenarios

import (
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// itbenchScenarios retell faults of ITBench (github.com/itbench-hub/
// ITBench, Apache-2.0), a public benchmark of incidents on Kubernetes, that
// no other scenario covers: the pods stay Ready and only callers' logs say
// that something is wrong.
func itbenchScenarios() []scenario {
	return []scenario{releaseCallsWrongPort(), cacheAsksForPassword()}
}

// itbenchShop is the caller, which stays Ready, and what it calls.
func itbenchShop(c *cluster, caller, called string, port int32) (
	front, back *workload, sampled [][]string,
) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
	back = c.deployment("shop", called,
		"registry.example.com/"+called+":3", 1)
	c.list(back.objects())
	pod := back.pod(0, "n2")
	c.list(pod, clusterService(c, "shop", called, port),
		trafficSlice(c, called, pod))
	front = c.deployment("shop", caller,
		"registry.example.com/"+caller+":2", 1)
	configTemplate(front, func(spec *corev1.PodSpec) {
		spec.Containers[0].Env = []corev1.EnvVar{{Name: "BACKEND_ADDR",
			Value: c.n(called) + ":" + strconv.Itoa(int(port))}}
	})
	c.list(front.objects())
	c.list(front.pod(0, "n1"))
	for range 4 {
		sampled = cleanWindow(c, deploymentID(front), sampled)
	}
	return front, back, sampled
}

func deploymentID(w *workload) inventory.EntityID {
	return inventory.CoreID(kube.KindDeployment, w.deployment.Namespace,
		w.deployment.Name)
}

// releaseCallsWrongPort is ITBench 16 and 24: a release sets a dependency's
// address to a port nothing listens on. The new pod is Ready.
func releaseCallsWrongPort() scenario {
	return scenario{
		expect: expectation{
			Name: "release-env-wrong-port-pods-ready",
			Description: "A release points BACKEND_ADDR at a wrong port; " +
				"the new pod is Ready and logs refused connections.",
			Root: "deployment/shop/shipping", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/quote",
				"service/shop/quote", "node//n1", "node//n2"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			front, _, sampled := itbenchShop(c, "shipping", "quote", 8080)
			old := front.pod(0, "n1")
			rs := front.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Env[0].Value = c.n("quote") + ":9999"
			})
			c.update(front.deployment)
			c.create(rs)
			c.create(front.pod(0, "n1", startedNow))
			c.remove(old)
			c.after(20 * time.Second)
			failingWindows(c, deploymentID(front), sampled, 8,
				"error: failed to get quote: Post \"http://quote:9999/"+
					"getquote\": dial tcp 10.96.40.7:9999: connect: "+
					"connection refused")
		},
	}
}

// cacheAsksForPassword is ITBench 34: the cache is released with a password
// its caller does not send. Both stay Ready.
func cacheAsksForPassword() scenario {
	return scenario{
		expect: expectation{
			Name: "cache-release-requires-password-callers-ready",
			Description: "A release makes the cache require a password; " +
				"its caller stays Ready and logs NOAUTH.",
			Root: "deployment/shop/valkey", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/cart", "node//n1",
				"node//n2"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			front, back, sampled := itbenchShop(c, "cart", "valkey", 6379)
			old := back.pod(0, "n2")
			rs := back.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Args = []string{"--requirepass", "x"}
			})
			c.update(back.deployment)
			c.create(rs)
			pod := back.pod(0, "n2", startedNow)
			c.create(pod)
			c.remove(old)
			c.update(trafficSlice(c, "valkey", pod))
			c.after(20 * time.Second)
			failingWindows(c, deploymentID(front), sampled, 8,
				"error: could not read cart from valkey:6379: NOAUTH "+
					"Authentication required.")
		},
	}
}
