package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// gatewayScenarios are what the ingress and gateway pods count.
func gatewayScenarios() []scenario {
	return []scenario{
		gatewayCallsStoppedWorkload(), gatewayRouteEditedWrong(),
		gatewaySteadyErrorsQuiet(), gatewayNotFoundNoEditQuiet(),
		gatewayStoppedBesideEdit(),
	}
}

// gatewayCounted records on a Service what a gateway counted; a zero
// since is a failure kwatch never saw begin.
func gatewayCounted(
	c *cluster, service string, requests, errs, notFound float64,
	since time.Time,
) {
	attrs := map[string]inventory.Value{
		kube.AttrGatewayRequests: inventory.Number(requests),
		kube.AttrGatewayErrors:   inventory.Number(errs),
		kube.AttrGatewayNotFound: inventory.Number(notFound),
		kube.AttrGatewayTimeouts: inventory.Number(0),
	}
	if !since.IsZero() {
		attrs[kube.AttrGatewayFailingSince] = inventory.Time(since)
	}
	c.emit(inventory.Observation{Kind: inventory.Observed,
		Source: "gateway-metrics", At: c.now,
		Entity: inventory.CoreID(kube.KindService, "shop",
			c.n(service)),
		Attributes: attrs})
}

// gatewayBackend lists a healthy workload with its Service.
func gatewayBackend(c *cluster, name string) {
	w := c.deployment("shop", name,
		"registry.example.com/"+name+":1", 1)
	pod := w.pod(0, "n1", startedNow)
	c.list(w.objects())
	c.list(pod, clusterService(c, "shop", name, 8080),
		trafficSlice(c, name, pod))
}

// gatewayCallsStoppedWorkload: orders is held at zero replicas; no log
// names it, but the gateway counts 503s for it.
func gatewayCallsStoppedWorkload() scenario {
	return scenario{
		expect: expectation{
			Name: "gateway-503s-to-service-at-zero-replicas",
			Description: "A Service's Deployment is at zero replicas and " +
				"a gateway kwatch knows no route of answers callers with 503.",
			Root: "deployment/shop/orders", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			orders := c.deployment("shop", "orders",
				"registry.example.com/orders:3", 0)
			c.list(orders.objects())
			c.list(clusterService(c, "shop", "orders", 8080),
				trafficSlice(c, "orders"))
			c.after(30 * time.Minute)
			gatewayCounted(c, "orders", 40, 37, 0, time.Time{})
			c.after(10 * time.Minute)
		},
	}
}

// gatewayRouteEditedWrong: the Ingress is edited to send to another
// Service, which answers 404 from then on.
func gatewayRouteEditedWrong() scenario {
	return scenario{
		expect: expectation{
			Name: "gateway-404s-after-ingress-edited-to-wrong-service",
			Description: "An Ingress is edited to route to the wrong " +
				"Service, whose requests then answer 404.",
			Root: "ingress/shop/shop", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "deployment/shop/admin"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			gatewayBackend(c, "storefront")
			gatewayBackend(c, "admin")
			c.list(trafficIngress(c, "storefront", ""))
			c.after(30 * time.Minute)
			c.update(trafficIngress(c, "admin", ""))
			c.after(time.Minute)
			began := c.now
			c.after(time.Minute)
			gatewayCounted(c, "admin", 52, 0, 50, began)
			c.after(10 * time.Minute)
		},
	}
}

// gatewaySteadyErrorsQuiet: a Service that always failed a little, next
// to a fresh edit of its Ingress.
func gatewaySteadyErrorsQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "gateway-steady-errors-beside-ingress-edit",
			Description: "A Service answers a few 500s all along; its " +
				"Ingress is edited.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			gatewayBackend(c, "storefront")
			c.list(trafficIngress(c, "storefront", ""))
			c.after(30 * time.Minute)
			gatewayCounted(c, "storefront", 900, 3, 0, time.Time{})
			edited := trafficIngress(c, "storefront", "")
			edited.Spec.Rules[0].Host = "store.example.com"
			c.update(edited)
			c.after(2 * time.Minute)
			gatewayCounted(c, "storefront", 1800, 7, 0, time.Time{})
			c.after(10 * time.Minute)
		},
	}
}

// gatewayNotFoundNoEditQuiet: 404s begin with no edit next to them.
func gatewayNotFoundNoEditQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "gateway-404s-begin-without-any-edit",
			Description: "Callers start to ask a healthy Service for " +
				"pages it does not have; nothing was edited.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			gatewayBackend(c, "storefront")
			c.list(trafficIngress(c, "storefront", ""))
			c.after(30 * time.Minute)
			began := c.now
			c.after(time.Minute)
			gatewayCounted(c, "storefront", 60, 0, 40, began)
			c.after(10 * time.Minute)
		},
	}
}

// gatewayStoppedBesideEdit: the look-alike of a bad edit. The Ingress
// is edited just before the gateway counts 503s, but the Service's
// workload is at zero replicas: the edit is not why.
func gatewayStoppedBesideEdit() scenario {
	return scenario{
		expect: expectation{
			Name: "gateway-503s-at-zero-beside-ingress-edit",
			Description: "The Ingress is edited while the Service it " +
				"routes to has a Deployment at zero replicas.",
			Root: "deployment/shop/orders", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			orders := c.deployment("shop", "orders",
				"registry.example.com/orders:3", 0)
			c.list(orders.objects())
			c.list(clusterService(c, "shop", "orders", 8080),
				trafficSlice(c, "orders"),
				trafficIngress(c, "orders", ""))
			c.after(30 * time.Minute)
			edited := trafficIngress(c, "orders", "")
			edited.Spec.Rules[0].Host = "orders.example.com"
			c.update(edited)
			c.after(time.Minute)
			began := c.now
			c.after(time.Minute)
			gatewayCounted(c, "orders", 40, 37, 0, began)
			c.after(10 * time.Minute)
		},
	}
}
