package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// apiThrottlingScenarios are an API server that refuses requests for
// lack of capacity (priority and fairness) while controllers fall behind.
func apiThrottlingScenarios() []scenario {
	return []scenario{apiServerThrottlingStallsControllers(),
		throttledClientOwnRollout(), throttleBlipClientsRecover(),
		leadersLostTogether(), oneLeaderLost()}
}

// apiServerThrottlingStallsControllers: priority and fairness rejects
// twelve requests a second for minutes. Three Deployments are edited and
// their controller, which is healthy but cannot get its requests through,
// never observes the new generation. The API server is the root, not the
// controller manager or the Deployments.
func apiServerThrottlingStallsControllers() scenario {
	return scenario{
		expect: expectation{
			Name: "apiserver-throttling-stalls-controllers",
			Description: "The API server rejects requests with 429 for " +
				"minutes; three edited Deployments are never reconciled " +
				"while the controller manager is healthy.",
			Root: "apiserver//kube-apiserver", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/cart",
				"deployment/shop/search", "deployment/service-c/invoices",
				"controller-manager//kube-controller-manager"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			pool := controlPlanePool(c)
			c.probe(kube.ControllerManager, "")
			c.after(time.Minute)
			for _, w := range pool {
				edited := w.deployment.DeepCopy()
				edited.Generation++
				edited.Spec.Template.Annotations = map[string]string{
					"kubectl.kubernetes.io/restartedAt": c.now.UTC().
						Format(time.RFC3339),
				}
				w.deployment = edited
				c.update(edited)
			}
			for range 14 {
				apiLoad(c, map[string]inventory.Value{
					kube.AttrThrottledRate:  inventory.Number(12),
					kube.AttrThrottledLevel: inventory.Text("workload-low"),
					kube.AttrQueuedRequests: inventory.Number(180),
				})
				c.probe(kube.ControllerManager, "")
				c.after(30 * time.Second)
			}
		},
	}
}

// throttledClientOwnRollout: a new revision of one controller lists
// every object in a loop. The API server throttles, and only that
// controller crash-loops quoting the 429; every other workload runs. The
// controller's own rollout is the root: the throttling is its doing,
// and no other client is refused.
func throttledClientOwnRollout() scenario {
	return scenario{
		expect: expectation{
			Name: "throttled-client-own-rollout",
			Description: "One controller's new revision floods the API " +
				"server and is the only workload that fails, quoting " +
				"the API server's 429; its rollout is the cause.",
			Root: "deployment/ops/indexer", Tier: "notify",
			MaxMessages: 3,
			// The API server's own throttling is reported as well; it
			// is the indexer's doing, so it may not be blamed.
			Unrelated:    []string{"apiserver//kube-apiserver"},
			MustNotBlame: []string{"node//n1", "node//n2"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			controlPlanePool(c)
			w := c.deployment("ops", "indexer",
				"registry.example.com/indexer:4.1", 2)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.probe(kube.APIServer, "")
			c.after(5 * time.Minute)
			rs := w.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Image = "registry.example.com/" +
					"indexer:4.2"
			})
			c.update(w.deployment)
			c.create(rs)
			message := "failed to list *v1.ConfigMap: the server has " +
				"received too many requests and has asked us to try " +
				"again later (get configmaps)"
			for round := int32(1); round <= 10; round++ {
				apiLoad(c, map[string]inventory.Value{
					kube.AttrThrottledRate:  inventory.Number(9),
					kube.AttrThrottledLevel: inventory.Text("workload-low"),
				})
				if round > 4 {
					c.update(w.pod(0, "n1", startedNow, crashLoop(1,
						"Error", message, round-4)),
						w.pod(1, "n2", startedNow, crashLoop(1,
							"Error", message, round-4)))
					w.setReady(0)
					c.update(w.deployment, w.replicaSet)
				}
				c.after(time.Minute)
			}
		},
	}
}

// throttleBlipClientsRecover: the API server throttles for a few
// minutes; two workloads restart once quoting its 429 and are ready
// again a minute later, when the throttling ends. Nothing lasts long
// enough to report.
func throttleBlipClientsRecover() scenario {
	return scenario{
		expect: expectation{
			Name: "apiserver-throttle-blip-clients-recover",
			Description: "A short spell of API server throttling makes " +
				"two workloads restart once; both recover with the API " +
				"server within a minute.",
			Quiet: true,
			Tail:  duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			pool := controlPlanePool(c)[:2]
			c.probe(kube.APIServer, "")
			c.after(5 * time.Minute)
			message := "failed to list *v1.Secret: the server has " +
				"received too many requests and has asked us to try " +
				"again later (get secrets)"
			nodes := []string{"n1", "n2"}
			for round := int32(1); round <= 4; round++ {
				apiLoad(c, map[string]inventory.Value{
					kube.AttrThrottledRate:  inventory.Number(6),
					kube.AttrThrottledLevel: inventory.Text("workload-low"),
				})
				if round == 4 {
					gap2CrashPods(c, pool, nodes, []int{0}, message, 1)
				}
				c.after(time.Minute)
			}
			apiLoad(c, map[string]inventory.Value{
				kube.AttrThrottledRate: inventory.Number(0),
			})
			for _, w := range pool {
				c.update(w.pod(0, "n1"))
				w.setReady(2)
				c.update(w.objects())
			}
		},
	}
}
