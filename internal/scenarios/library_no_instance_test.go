package scenarios

import (
	"slices"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// noInstanceLine is what Spring Cloud's load balancer logs when it found
// nothing behind the service it calls. It does not say which one.
const noInstanceLine = "2026-01-05 10:12:01.231 ERROR 1 --- [exec-3] " +
	"shop.CartController : Service Instance cannot be null"

// noInstanceOf: orders, stock and their caller are applied together, the
// stopped ones with zero replicas. One stopped workload is the one the
// caller misses; two leave it open.
func noInstanceOf(stopped ...string) scenario {
	expect := expectation{
		Name: "caller-finds-no-instance-of-a-service",
		Description: "A new caller's load balancer finds no instance of " +
			"a service it does not name; one new Deployment behind a " +
			"Service is at zero replicas.",
		Root: "deployment/shop/orders", Tier: "notify", MaxMessages: 1,
		MustNotBlame: []string{"node//n1", "deployment/shop/stock"},
		Tail:         duration(10 * time.Minute),
	}
	if len(stopped) > 1 {
		expect.Name = "caller-finds-no-instance-two-at-zero"
		expect.Description = "A new caller's load balancer finds no " +
			"instance of a service it does not name; two new Deployments " +
			"behind Services are at zero replicas."
		expect.Root = "unknown"
		expect.MustNotBlame = append(expect.MustNotBlame,
			"deployment/shop/orders")
	}
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"))
		c.after(10 * time.Minute)
		noInstanceBackend(c, "orders", slices.Contains(stopped, "orders"))
		noInstanceBackend(c, "stock", slices.Contains(stopped, "stock"))
		noInstanceCaller(c)
	}}
}

// noInstanceBackend applies a Deployment with its Service.
func noInstanceBackend(c *cluster, name string, stopped bool) {
	image := "registry.example.com/" + name + ":3"
	if stopped {
		w := c.deployment("shop", name, image, 0)
		w.deployment.CreationTimestamp = metav1.NewTime(c.now)
		c.create(w.objects())
		c.create(clusterService(c, "shop", name, 5050),
			trafficSlice(c, name))
		return
	}
	w := c.deployment("shop", name, image, 1)
	w.deployment.CreationTimestamp = metav1.NewTime(c.now)
	pod := w.pod(0, "n1", startedNow)
	c.create(w.objects())
	c.create(clusterService(c, "shop", name, 5050), pod,
		trafficSlice(c, name, pod))
}

// noInstanceCaller applies the caller, which fails from its first call.
func noInstanceCaller(c *cluster) {
	front := c.deployment("shop", "front", "registry.example.com/front:2", 1)
	front.deployment.CreationTimestamp = metav1.NewTime(c.now)
	c.create(front.objects())
	c.create(front.pod(0, "n1", startedNow))
	c.after(20 * time.Second)
	failingWindows(c, deploymentID(front), nil, 8, noInstanceLine)
}

// noInstanceOfAParkedOne: the only Deployment at zero was parked long
// before the caller came: nothing says the caller wants it.
func noInstanceOfAParkedOne() scenario {
	return scenario{
		expect: expectation{
			Name: "caller-finds-no-instance-one-parked-long-ago",
			Description: "A new caller's load balancer finds no instance " +
				"of a service it does not name; the one Deployment at " +
				"zero replicas was parked long ago.",
			Root: "unknown", Tier: "notify", MaxMessages: 1,
			MustNotBlame: []string{"node//n1", "deployment/shop/orders"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			orders := c.deployment("shop", "orders",
				"registry.example.com/orders:3", 0)
			c.list(c.node("n1", "zone-a"))
			c.list(orders.objects())
			c.list(clusterService(c, "shop", "orders", 5050),
				trafficSlice(c, "orders"))
			c.after(10 * time.Minute)
			noInstanceCaller(c)
		},
	}
}
