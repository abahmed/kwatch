package scenarios

import (
	"time"

	appsv1 "k8s.io/api/apps/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// scaleZeroScenarios are workloads scaled to zero replicas.
func scaleZeroScenarios() []scenario {
	return append([]scenario{scaledToZeroRouted(), scaledToZeroUnrouted(),
		scaledToZeroBlueGreen(), scaledToZeroParked(),
		scaledToZeroParkedRewritten(), scaledToZeroParkedNewIngress()},
		configRoutedScenarios()...)
}

// scaledToZeroRouted: someone scales the shop API to zero while the
// shop Ingress still routes to its Service.
func scaledToZeroRouted() scenario {
	return scenario{
		expect: expectation{
			Name: "scaled-to-zero-routed",
			Description: "A Deployment is scaled to zero replicas by " +
				"kubectl-scale while an Ingress still routes to its " +
				"Service.",
			Root: "deployment/shop/api", Tier: "notify", MaxMessages: 2,
			Tail: duration(15 * time.Minute),
		},
		build: func(c *cluster) { buildScaledToZero(c, true, false) },
	}
}

// scaledToZeroUnrouted: the same scale-down, but nothing routes to the
// Service: a paused workload nobody calls is not news.
func scaledToZeroUnrouted() scenario {
	return scenario{
		expect: expectation{
			Name: "scaled-to-zero-unrouted",
			Description: "A Deployment is scaled to zero replicas and no " +
				"Ingress routes to its Service.",
			Quiet: true, Tail: duration(15 * time.Minute),
		},
		build: func(c *cluster) { buildScaledToZero(c, false, false) },
	}
}

// scaledToZeroBlueGreen: the blue Deployment is scaled to zero while an
// Ingress still routes to its Service, but the green Deployment behind
// the same selector keeps the Service's endpoints ready: traffic is
// still answered, so there is nothing to report.
func scaledToZeroBlueGreen() scenario {
	return scenario{
		expect: expectation{
			Name: "scaled-to-zero-blue-green",
			Description: "A Deployment is scaled to zero while an " +
				"Ingress routes to its Service, and another Deployment " +
				"behind the same Service keeps its endpoints ready.",
			Quiet: true, Tail: duration(15 * time.Minute),
		},
		build: func(c *cluster) { buildScaledToZero(c, true, true) },
	}
}

// scaledToZeroParked: kwatch starts while a Deployment has been at zero
// replicas for weeks and an Ingress still routes to its Service. It is
// left over, not news: the digest names it and nobody is notified.
func scaledToZeroParked() scenario {
	return scenario{
		expect: expectation{
			Name: "scaled-to-zero-parked",
			Description: "A Deployment has been at zero replicas for " +
				"thirty days, by the API server's record, when kwatch " +
				"starts; an Ingress still routes to its Service.",
			Root: "deployment/shop/api", Tier: "digest", MaxMessages: 2,
			Tail: duration(15 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w := c.deployment("shop", "api",
				"registry.example.com/api:1.0", 0)
			w.deployment.ManagedFields = []metav1.ManagedFieldsEntry{{
				Manager:   "argocd-controller",
				Operation: metav1.ManagedFieldsOperationUpdate,
				Time:      &metav1.Time{Time: c.now.Add(-30 * 24 * time.Hour)},
			}}
			c.list(w.objects())
			c.list(clusterService(c, "shop", "api", 8080))
			c.list(trafficIngress(c, "api", ""))
			c.after(30 * time.Minute)
		},
	}
}

// scaledToZeroParkedRewritten: a Deployment parked at zero for weeks
// whose GitOps tool and an operator keep writing to it, so the latest
// write the API server records is always minutes old. The writes leave
// the replicas alone: it stays a leftover in the digest, never news,
// and it does not resolve and reopen with each write.
func scaledToZeroParkedRewritten() scenario {
	return scenario{
		expect: expectation{
			Name: "scaled-to-zero-parked-rewritten",
			Description: "A Deployment has been at zero replicas for " +
				"thirty days while an Ingress still routes to its " +
				"Service; a GitOps tool and an operator write to it " +
				"every few minutes without changing its replicas.",
			Root: "deployment/shop/api", Tier: "digest", MaxMessages: 2,
			Tail: duration(15 * time.Minute),
		},
		build: func(c *cluster) {
			w := parkedShop(c)
			c.list(trafficIngress(c, "api", ""))
			for i := range 12 {
				c.after(7 * time.Minute)
				manager := "argocd-controller"
				if i%2 == 1 {
					manager = "operator"
				}
				w.deployment = rewritten(w.deployment, manager, c.now)
				c.update(w.deployment)
			}
		},
	}
}

// scaledToZeroParkedNewIngress: a Deployment parked at zero for weeks
// gets a new Ingress routing to its Service. Traffic starts reaching a
// workload with no replicas: that is news, whatever the age of the
// scale-down.
func scaledToZeroParkedNewIngress() scenario {
	return scenario{
		expect: expectation{
			Name: "scaled-to-zero-parked-new-ingress",
			Description: "A Deployment has been at zero replicas for " +
				"thirty days when a new Ingress is created that routes " +
				"to its Service.",
			Root: "deployment/shop/api", Tier: "notify", MaxMessages: 2,
			Tail: duration(15 * time.Minute),
		},
		build: func(c *cluster) {
			parkedShop(c)
			c.after(30 * time.Minute)
			ing := trafficIngress(c, "api", "")
			ing.CreationTimestamp = metav1.NewTime(c.now)
			c.create(ing)
			c.after(30 * time.Minute)
		},
	}
}

// parkedShop lists shop/api at zero replicas since thirty days ago, by
// the API server's record, with its Service.
func parkedShop(c *cluster) *workload {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "api", "registry.example.com/api:1.0", 0)
	w.deployment = rewritten(w.deployment, "argocd-controller",
		c.now.Add(-30*24*time.Hour))
	c.list(w.objects())
	c.list(clusterService(c, "shop", "api", 8080))
	return w
}

// rewritten is d after a write by manager at at that leaves its spec
// as it was.
func rewritten(
	d *appsv1.Deployment, manager string, at time.Time,
) *appsv1.Deployment {
	out := d.DeepCopy()
	out.ManagedFields = []metav1.ManagedFieldsEntry{{
		Manager:   manager,
		Operation: metav1.ManagedFieldsOperationUpdate,
		Time:      &metav1.Time{Time: at},
	}}
	return out
}

func buildScaledToZero(c *cluster, routed, otherServes bool) {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "api", "registry.example.com/api:1.0", 3)
	c.list(w.objects())
	c.list(clusterService(c, "shop", "api", 8080))
	if routed {
		c.list(trafficIngress(c, "api", ""))
	}
	if otherServes {
		green := c.deployment("shop", "api-green",
			"registry.example.com/api:2.0", 1)
		c.list(green.objects())
		slice := clusterSlice(c, "shop", "api", green.pod(0, "n1"))
		port := int32(8080)
		slice.Ports = []discoveryv1.EndpointPort{{Port: &port}}
		c.list(slice)
	}
	c.after(30 * time.Minute)
	zero := int32(0)
	scaled := w.deployment.DeepCopy()
	scaled.Spec.Replicas = &zero
	scaled.Status.Replicas, scaled.Status.ReadyReplicas = 0, 0
	scaled.Status.AvailableReplicas, scaled.Status.UpdatedReplicas = 0, 0
	scaled.ManagedFields = []metav1.ManagedFieldsEntry{{
		Manager: "kubectl-scale", Operation: metav1.ManagedFieldsOperationUpdate,
		Time: &metav1.Time{Time: c.now},
	}}
	c.update(scaled)
}
