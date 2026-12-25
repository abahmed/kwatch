package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// slowCallerReleased: a caller was just released, and the Service it
// calls is throttled: every caller is slow with it.
func slowCallerReleased() scenario {
	expect := slowExpectation("slow-requests-caller-released",
		"A caller is released shortly before it, another caller and the "+
			"throttled Service they call are slow.",
		"deployment/shop/stock")
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"))
		_, pods := slowApp(c, "stock", nil)
		calls := func(spec *corev1.PodSpec) {
			spec.Containers[0].Env = []corev1.EnvVar{{Name: "STOCK_URL",
				Value: "http://" + c.n("stock") + ":8080"}}
		}
		web, _ := slowApp(c, "cart", calls)
		slowApp(c, "admin", calls)
		c.after(30 * time.Minute)
		next := web.rollout(func(spec *corev1.PodSpec) {
			spec.Containers[0].Image = "registry.example.com/cart:2"
		})
		c.update(web.deployment)
		c.list(next, web.pod(0, "n1"), web.pod(1, "n1"))
		c.after(6 * time.Minute)
		slowFor(c, 20, func() {
			appReading(c, pods, kube.AttrThrottledPct, 80)
		}, "stock", "cart", "admin")
	}}
}

// Slow Services with several facts beside them: one explains, the
// others are look-alikes.

// slowReleaseThrottled: the new image is throttled. The release is true
// and the throttling is what holds the requests.
func slowReleaseThrottled() scenario {
	return scenario{
		expect: slowExpectation("slow-requests-released-and-throttled",
			"A new image is rolled out and its pods are throttled at "+
				"their CPU limit; requests are slow.",
			"deployment/shop/quotes"),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w, _ := slowApp(c, "quotes", nil)
			c.after(30 * time.Minute)
			next := w.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Image = "registry.example.com/quotes:2"
			})
			c.update(w.deployment)
			pods := []*corev1.Pod{w.pod(0, "n1"), w.pod(1, "n1")}
			c.list(next, pods[0], pods[1])
			c.after(6 * time.Minute)
			slowFor(c, 20, func() {
				appReading(c, pods, kube.AttrThrottledPct, 80)
			}, "quotes")
		},
	}
}

// slowReleasedOnStalledNode: a new image came minutes before, and the
// node of the pods stalls on its disk when the requests become slow.
func slowReleasedOnStalledNode() scenario {
	return scenario{
		expect: slowExpectation("slow-requests-released-on-stalled-node",
			"A new image is rolled out, and then the node of its pods "+
				"stalls on disk IO; requests are slow.", "node//n1"),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w, _ := slowApp(c, "invoices", nil)
			c.after(30 * time.Minute)
			next := w.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Image = "registry.example.com/invoices:2"
			})
			c.update(w.deployment)
			c.list(next, w.pod(0, "n1"), w.pod(1, "n1"))
			c.after(6 * time.Minute)
			slowFor(c, 20, func() {
				nodeReading(c, kube.AttrIOPSI, 45)
			}, "invoices")
		},
	}
}

// slowThrottledOnBusyNode: the pods are throttled at their own limit on
// a node whose disk is nearly out of space and stalls for a moment.
func slowThrottledOnBusyNode() scenario {
	expect := slowExpectation("slow-requests-throttled-on-busy-node",
		"Throttled pods on a node with a full disk and a moment of disk "+
			"IO pressure; requests are slow.", "deployment/shop/thumbs")
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"))
		_, pods := slowApp(c, "thumbs", nil)
		c.after(30 * time.Minute)
		rounds := 0
		slowFor(c, 20, func() {
			appReading(c, pods, kube.AttrThrottledPct, 90)
			stall := 45.0
			if rounds++; rounds > 3 {
				stall = 1
			}
			c.emit(inventory.Observation{Kind: inventory.Observed,
				Source: kube.StatsSource, At: c.now,
				Entity: inventory.CoreID(kube.KindNode, "", c.n("n1")),
				Attributes: map[string]inventory.Value{
					kube.AttrFSUsedPct: inventory.Number(97),
					kube.AttrIOPSI:     inventory.Number(stall),
				}})
		}, "thumbs")
	}}
}

// slowSharedNodeStall: three Services on a stalled node are slow and
// one of them is near its memory limit and throttled for a moment. The node is
// what they share.
func slowSharedNodeStall() scenario {
	expect := slowExpectation("slow-requests-shared-node-stall",
		"Three Services on one node are slow while it stalls on disk IO; "+
			"one is near its memory limit and throttled for a moment.", "node//n1")
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"))
		_, pods := slowApp(c, "index", func(spec *corev1.PodSpec) {
			spec.Containers[0].Resources.Limits = corev1.ResourceList{
				corev1.ResourceMemory: resource.MustParse("1Gi")}
		})
		slowApp(c, "feed", nil)
		slowApp(c, "tags", nil)
		c.after(30 * time.Minute)
		rounds := 0
		slowFor(c, 20, func() {
			throttled := 0.0
			if rounds++; rounds >= 10 && rounds < 13 {
				throttled = 60
			}
			for _, pod := range pods {
				c.emit(inventory.Observation{Kind: inventory.Observed,
					Source: "cadvisor", At: c.now, Entity: containerOf(pod),
					Attributes: map[string]inventory.Value{
						kube.AttrMemoryRSS:    inventory.Number(0.91 * gib),
						kube.AttrThrottledPct: inventory.Number(throttled),
					}})
			}
			nodeReading(c, kube.AttrIOPSI, 45)
		}, "index", "feed", "tags")
	}}
}

// slowThrottledFullVolume: a throttled writer whose volume is also
// nearly out of space still writes; the CPU limit is what holds it.
func slowThrottledFullVolume() scenario {
	expect := slowExpectation("slow-requests-throttled-with-full-volume",
		"Throttled pods whose volume is 96% full are slow.",
		"deployment/shop/archive")
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"))
		claim := storageBoundClaim(c, "shop", "blobs", "standard",
			"100Gi", "pv-blobs")
		c.list(scheduleClass(c, "standard", "Immediate"), claim)
		w := c.deployment("shop", "archive",
			"registry.example.com/archive:1", 1)
		storageMount(w, claim.Name)
		c.list(w.objects())
		pod := w.pod(0, "n1")
		c.list(pod, clusterService(c, "shop", "archive", 8080),
			trafficSlice(c, "archive", pod))
		c.after(30 * time.Minute)
		slowFor(c, 20, func() {
			appReading(c, []*corev1.Pod{pod}, kube.AttrThrottledPct, 90)
			c.emit(volumeStats(c, "shop", "blobs", 96*gib, 100*gib, 2))
		}, "archive")
	}}
}
