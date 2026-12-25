package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// crossedRouteScenarios are gateways whose file sends one route to a
// Service. Every program runs and answers, and nothing logs an error.
func crossedRouteScenarios() []scenario {
	gateway := func(name, description, orders string, quiet bool,
		since time.Duration) scenario {
		expect := expectation{Name: name, Description: description,
			Quiet: quiet, Tail: duration(15 * time.Minute)}
		if !quiet {
			expect.Root, expect.Tier = "deployment/shop/gateway", "notify"
			expect.MaxMessages = 1
			expect.MustNotBlame = []string{"service/shop/cart",
				"deployment/shop/cart", "service/shop/orders"}
		}
		return scenario{expect: expect, build: func(c *cluster) {
			crossedShop(c, orders, since)
		}}
	}
	return []scenario{
		gateway("gateway-route-leads-to-another-service",
			"A new gateway sends /orders to Service cart; no route "+
				"leads to Service orders.", "cart", false, 0),
		gateway("gateway-route-leads-to-its-own-service",
			"The same gateway with every route to its own Service.",
			"orders", true, 0),
		gateway("gateway-route-leads-to-a-further-service",
			"The gateway sends /orders to orders-next, a new version "+
				"no other route is named after.", "orders-next", true, 0),
		gateway("gateway-route-always-led-to-another-service",
			"A gateway that has run for days sends /orders to cart.",
			"cart", true, 72*time.Hour),
	}
}

func crossedShop(c *cluster, orders string, age time.Duration) {
	c.list(c.node("n1", "zone-a"))
	file := ""
	for _, name := range []string{"cart", "users", "seats", "food",
		"orders", "orders-next"} {
		w := c.deployment("shop", name, "registry.example.com/"+name+":1", 1)
		pod := w.pod(0, "n1", running)
		c.list(w.objects())
		c.list(pod, clusterService(c, "shop", name, 8080),
			trafficSlice(c, name, pod))
		target := name
		if name == "orders" {
			target = orders
		}
		if name != "orders-next" {
			file += "location /" + c.n(name) + "/ {\n  proxy_pass http://" +
				c.n(target) + ":8080;\n}\n"
		}
	}
	c.after(10 * time.Minute)
	made := metav1.NewTime(c.now.Add(-age))
	routes := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: c.n("routes"), Namespace: c.n("shop"), UID: "uid-routes",
		CreationTimestamp: made},
		Data: map[string]string{"nginx.conf": file}}
	// The informer keeps only what the routes say.
	kept, _ := kube.NewDigester([]byte("scenario")).HashConfigMapData(routes)
	gateway := c.deployment("shop", "gateway", "nginx:1.29", 1)
	volumes := []corev1.Volume{configVolume("routes", c.n("routes"))}
	gateway.deployment.Spec.Template.Spec.Volumes = volumes
	pod := gateway.pod(0, "n1", running)
	pod.Spec.Volumes = volumes
	pod.CreationTimestamp = made
	if age > 0 {
		c.list(kept.(*corev1.ConfigMap))
		c.list(gateway.objects())
		c.list(pod)
	} else {
		c.create(kept.(*corev1.ConfigMap))
		c.create(gateway.objects())
		c.create(pod)
	}
	c.after(10 * time.Minute)
}
