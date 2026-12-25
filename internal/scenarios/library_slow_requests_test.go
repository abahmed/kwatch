package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// slowRequestScenarios are Services whose requests stay slow, with and
// without a cause that can be read.
func slowRequestScenarios() []scenario {
	return []scenario{
		slowThrottled(), slowMemoryLimit(), slowNodeStall(),
		slowNodeDiskFull(), slowVolumeFull(), slowAfterRelease(),
		slowCallersOneOrigin(), slowNoCauseQuiet(),
		slowReleaseThrottled(),
		slowReleasedOnStalledNode(), slowThrottledOnBusyNode(),
		slowSharedNodeStall(), slowThrottledFullVolume(),
		slowCallerReleased(),
	}
}

// slowRead is one round of request durations of a Service: most of its
// requests took over a second since began.
func slowRead(c *cluster, service string, began time.Time) {
	c.emit(inventory.Observation{Kind: inventory.Observed,
		Source: "request-durations", At: c.now,
		Entity: inventory.CoreID(kube.KindService, "shop", c.n(service)),
		Attributes: map[string]inventory.Value{
			kube.AttrLatencySlowSince: inventory.Time(began),
			kube.AttrLatencySource:    inventory.Text("gateway"),
			kube.AttrLatencyRequests:  inventory.Number(140),
			kube.AttrLatencySlow:      inventory.Number(90),
			kube.AttrLatencyBound:     inventory.Number(1),
		}})
}

// slowFor keeps the Services slow for minutes, each round with the
// given readings beside it.
func slowFor(
	c *cluster, minutes int, beside func(), services ...string,
) {
	began := c.now.Add(-5 * time.Minute)
	for range minutes {
		if beside != nil {
			beside()
		}
		for _, service := range services {
			slowRead(c, service, began)
		}
		c.after(time.Minute)
	}
}

// slowApp is a two-replica workload behind a Service, its pods on n1.
func slowApp(
	c *cluster, name string, mutate func(*corev1.PodSpec),
) (*workload, []*corev1.Pod) {
	w := c.deployment("shop", name, "registry.example.com/"+name+":1", 2)
	if mutate != nil {
		configTemplate(w, mutate)
	}
	c.list(w.objects())
	pods := []*corev1.Pod{w.pod(0, "n1"), w.pod(1, "n1")}
	c.list(pods[0], pods[1], clusterService(c, "shop", name, 8080),
		trafficSlice(c, name, pods...))
	nodeReading(c, kube.AttrFSUsedPct, 40)
	return w, pods
}

// appReading is a kubelet reading of each pod's container.
func appReading(c *cluster, pods []*corev1.Pod, attr string, v float64) {
	for _, pod := range pods {
		c.emit(inventory.Observation{Kind: inventory.Observed,
			Source: "cadvisor", At: c.now,
			Entity:     containerOf(pod),
			Attributes: map[string]inventory.Value{attr: inventory.Number(v)},
		})
	}
}

func nodeReading(c *cluster, attr string, v float64) {
	c.emit(inventory.Observation{Kind: inventory.Observed,
		Source: kube.StatsSource, At: c.now,
		Entity:     inventory.CoreID(kube.KindNode, "", c.n("n1")),
		Attributes: map[string]inventory.Value{attr: inventory.Number(v)},
	})
}

func slowExpectation(name, description, root string) expectation {
	return expectation{Name: name, Description: description,
		Root: root, Tier: "digest", MaxMessages: 2}
}

// slowUnexplained is a slow Service beside a fact that does not slow a
// request: nothing is blamed.
func slowUnexplained(name, description string) expectation {
	return expectation{Name: name, Description: description,
		Quiet: true, Tail: duration(20 * time.Minute)}
}

func slowThrottled() scenario {
	return scenario{
		expect: slowExpectation("slow-requests-cpu-throttled",
			"Most requests to a Service take over a second while its "+
				"pods are throttled at their CPU limit.",
			"deployment/shop/checkout"),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			_, pods := slowApp(c, "checkout", nil)
			c.after(30 * time.Minute)
			slowFor(c, 20, func() {
				appReading(c, pods, kube.AttrThrottledPct, 80)
			}, "checkout")
		},
	}
}

func slowMemoryLimit() scenario {
	return scenario{
		expect: slowUnexplained("slow-requests-memory-near-limit",
			"Requests are slow while the pods run at 93% of memory."),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			_, pods := slowApp(c, "search", func(spec *corev1.PodSpec) {
				spec.Containers[0].Resources.Limits = corev1.ResourceList{
					corev1.ResourceMemory: resource.MustParse("1Gi")}
			})
			c.after(30 * time.Minute)
			slowFor(c, 20, func() {
				appReading(c, pods, kube.AttrMemoryRSS, 0.93*gib)
			}, "search")
		},
	}
}

func slowNodeStall() scenario {
	return scenario{
		expect: slowExpectation("slow-requests-node-disk-stalled",
			"Requests are slow while the node of the pods stalls on "+
				"disk IO.", "node//n1"),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			slowApp(c, "ledger", nil)
			c.after(30 * time.Minute)
			slowFor(c, 20, func() {
				nodeReading(c, kube.AttrIOPSI, 45)
			}, "ledger")
		},
	}
}

func slowNodeDiskFull() scenario {
	return scenario{
		expect: slowUnexplained("slow-requests-node-disk-full",
			"Requests are slow; the node's disk is 97% full."),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			slowApp(c, "uploads", nil)
			c.after(30 * time.Minute)
			slowFor(c, 20, func() {
				nodeReading(c, kube.AttrFSUsedPct, 97)
			}, "uploads")
		},
	}
}

func slowVolumeFull() scenario {
	return scenario{
		expect: slowUnexplained("slow-requests-volume-full",
			"Requests are slow; the volume of the pods is 97% full."),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			claim := storageBoundClaim(c, "shop", "data", "standard",
				"100Gi", "pv-data")
			c.list(scheduleClass(c, "standard", "Immediate"), claim)
			w := c.deployment("shop", "reports",
				"registry.example.com/reports:1", 1)
			storageMount(w, claim.Name)
			c.list(w.objects())
			pod := w.pod(0, "n1")
			c.list(pod, clusterService(c, "shop", "reports", 8080),
				trafficSlice(c, "reports", pod))
			c.after(30 * time.Minute)
			slowFor(c, 20, func() {
				c.emit(volumeStats(c, "shop", "data", 97*gib, 100*gib, 2))
			}, "reports")
		},
	}
}

func slowAfterRelease() scenario {
	return scenario{
		expect: slowExpectation("slow-requests-after-release",
			"A new image is rolled out and requests are slow from then "+
				"on.", "deployment/shop/pricing"),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w, _ := slowApp(c, "pricing", nil)
			c.after(30 * time.Minute)
			next := w.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Image = "registry.example.com/pricing:2"
			})
			c.update(w.deployment)
			c.list(next)
			c.after(6 * time.Minute)
			slowFor(c, 20, nil, "pricing")
		},
	}
}

// slowCallersOneOrigin: two Services call one that is throttled; all
// three are slow and there is one thing to say.
func slowCallersOneOrigin() scenario {
	expect := slowExpectation("slow-requests-callers-join-origin",
		"Two Services call a third whose pods are throttled; all three "+
			"are slow.", "deployment/shop/catalog")
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"))
		_, pods := slowApp(c, "catalog", nil)
		for _, caller := range []string{"web", "mobile"} {
			slowApp(c, caller, func(spec *corev1.PodSpec) {
				spec.Containers[0].Env = []corev1.EnvVar{{
					Name: "CATALOG_URL", Value: "http://" +
						c.n("catalog") + ":8080"}}
			})
		}
		c.after(30 * time.Minute)
		slowFor(c, 20, func() {
			appReading(c, pods, kube.AttrThrottledPct, 80)
		}, "catalog", "web", "mobile")
	}}
}

// slowNoCauseQuiet: requests are slow and nothing read says why.
func slowNoCauseQuiet() scenario {
	return scenario{
		expect: expectation{Name: "slow-requests-no-known-cause",
			Description: "Requests to a Service are slow; its pods, node " +
				"and disks read normal and nothing was released.",
			Quiet: true, Tail: duration(20 * time.Minute)},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			slowApp(c, "mailer", nil)
			c.after(30 * time.Minute)
			slowFor(c, 20, nil, "mailer")
		},
	}
}
