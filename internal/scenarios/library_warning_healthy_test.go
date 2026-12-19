package scenarios

import (
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	warnMountMessage = "MountVolume.SetUp failed for volume \"cfg\" : " +
		"failed to sync configmap cache: timed out waiting for the condition"
	warnQuotaMessage = "Error creating: pods \"service-a-x\" is " +
		"forbidden: exceeded quota: compute, requested: pods=1, used: " +
		"pods=20, limited: pods=20"
)

// warningHealthyScenarios are Warning events on a workload that stays
// healthy and ready, with the same events on one that is not. A single
// warning that never touched readiness is evidence, not an incident.
func warningHealthyScenarios() []scenario {
	return []scenario{
		healthyWarning("FailedMount", "Pod", warnMountMessage),
		healthyWarning("ProbeWarning", "Pod",
			"Readiness probe warning: Probe terminated redirects"),
		healthyWarning("FailedCreate", "ReplicaSet", warnQuotaMessage),
		healthyWarning("NodeNotReady", "Pod", "Node is not ready"),
		nodeBlipPodEvents(),
		mountStuck(), createShort(), probeWarningNotReady(),
		nodeDownPodEvents(), volumeRefreshFailing(),
	}
}

func healthyWarning(reason, kind, message string) scenario {
	return scenario{
		expect: expectation{
			Name: "healthy-warning-" + strings.ToLower(reason) + "-quiet",
			Description: "A single " + reason + " Warning on a " +
				"workload that stays ready.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "service-a",
				"registry.example.com/service-a:9", 2)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(10 * time.Minute)
			var obj metav1.Object = w.pod(0, "n1")
			if kind == "ReplicaSet" {
				obj = w.replicaSet
			}
			c.warn(c.warningEvent(obj, kind, reason, message,
				"kubelet", 1))
			c.after(5 * time.Minute)
		},
	}
}

// nodeBlipPodEvents: the node controller writes NodeNotReady on the pods
// of a node whose kubelet missed a heartbeat for under a minute; the pods
// never go not ready.
func nodeBlipPodEvents() scenario {
	return scenario{
		expect: expectation{
			Name: "healthy-warning-node-blip-pod-events-quiet",
			Description: "A node is NotReady for 45 seconds and its pods " +
				"get NodeNotReady events while they stay ready.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			n1 := c.node("n1", "zone-a")
			c.list(n1, c.node("n2", "zone-a"))
			w := c.deployment("shop", "service-a",
				"registry.example.com/service-a:9", 2)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(10 * time.Minute)
			setNodeReady(c, n1, false)
			c.warn(c.warningEvent(w.pod(0, "n1"), "Pod", "NodeNotReady",
				"Node is not ready", "node-controller", 1))
			c.after(45 * time.Second)
			setNodeReady(c, n1, true)
			c.after(5 * time.Minute)
		},
	}
}

// mountStuck: a pod waits in ContainerCreating on a volume that cannot be
// mounted, and the event repeats. This must still be told.
func mountStuck() scenario {
	return scenario{
		expect: expectation{
			Name: "warning-failedmount-pod-stuck",
			Description: "A pod stays in ContainerCreating with " +
				"FailedMount repeating.",
			Root: "deployment/shop/service-a", Tier: "notify",
			MaxMessages: 2, MustNotBlame: []string{"node//n1"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "service-a",
				"registry.example.com/service-a:9", 2)
			c.list(w.objects())
			c.list(w.pod(1, "n2"))
			pod := w.pod(0, "n1", createdAt(c.now),
				gapPending(waiting("ContainerCreating", "")))
			c.create(pod)
			w.setReady(1)
			c.update(w.deployment, w.replicaSet)
			for round := int32(1); round <= 6; round++ {
				c.after(time.Minute)
				c.warn(c.warningEvent(pod, "Pod", "FailedMount",
					warnMountMessage, "kubelet", round))
			}
		},
	}
}

// createShort: a controller keeps failing to create a pod and stays short
// of its replicas. This must still be told.
func createShort() scenario {
	return scenario{
		expect: expectation{
			Name: "warning-failedcreate-replicas-missing",
			Description: "A ReplicaSet cannot create its third pod " +
				"(quota) and stays short for twenty minutes.",
			Root: "deployment/shop/service-a", Tier: "notify",
			MaxMessages: 2,
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "service-a",
				"registry.example.com/service-a:9", 3)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			w.setReady(2)
			c.update(w.deployment, w.replicaSet)
			for round := int32(1); round <= 10; round++ {
				c.after(2 * time.Minute)
				c.warn(c.warningEvent(w.replicaSet, "ReplicaSet",
					"FailedCreate", warnQuotaMessage,
					"replicaset-controller", round))
			}
		},
	}
}

// probeWarningNotReady: the same ProbeWarning on a pod that is not ready.
func probeWarningNotReady() scenario {
	return scenario{
		expect: expectation{
			Name: "warning-probewarning-pod-not-ready",
			Description: "A pod is not ready, failing its readiness " +
				"probe, and also gets a ProbeWarning.",
			Root: "deployment/shop/service-a", Tier: "notify",
			MaxMessages: 2,
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "service-a",
				"registry.example.com/service-a:9", 2)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(10 * time.Minute)
			pod := w.pod(0, "n1", notReady)
			c.update(pod)
			w.setReady(1)
			c.update(w.deployment, w.replicaSet)
			c.warn(c.warningEvent(pod, "Pod", "ProbeWarning",
				"Readiness probe warning: Probe terminated redirects",
				"kubelet", 1))
			c.after(10 * time.Minute)
		},
	}
}

// nodeDownPodEvents: a node stays down, its pod goes not ready and gets
// NodeNotReady events. The node is the cause.
func nodeDownPodEvents() scenario {
	return scenario{
		expect: expectation{
			Name: "warning-nodenotready-node-down-pods-affected",
			Description: "A node stays NotReady and its pod, not ready, " +
				"gets NodeNotReady events.",
			Root: "node//n1", Tier: "page", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/service-a"},
		},
		build: func(c *cluster) {
			n1 := c.node("n1", "zone-a")
			c.list(n1, c.node("n2", "zone-a"))
			w := c.deployment("shop", "service-a",
				"registry.example.com/service-a:9", 2)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(10 * time.Minute)
			setNodeReady(c, n1, false)
			c.after(40 * time.Second)
			pod := w.pod(0, "n1", notReady)
			c.update(pod)
			w.setReady(1)
			c.update(w.deployment, w.replicaSet)
			c.warn(c.warningEvent(pod, "Pod", "NodeNotReady",
				"Node is not ready", "node-controller", 1))
			c.after(5 * time.Minute)
		},
	}
}

// volumeRefreshFailing: a pod that stays ready keeps failing to refresh a
// ConfigMap volume for twenty-five minutes, so it runs on stale config.
// It goes to the digest, never to a page.
func volumeRefreshFailing() scenario {
	return scenario{
		expect: expectation{
			Name: "healthy-pod-volume-refresh-failing-digest",
			Description: "A ready pod keeps failing to refresh a " +
				"ConfigMap volume for twenty-five minutes.",
			Root: "deployment/shop/service-a", Tier: "digest",
			MaxMessages: 1,
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "service-a",
				"registry.example.com/service-a:9", 2)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(10 * time.Minute)
			pod := w.pod(0, "n1")
			for round := int32(1); round <= 9; round++ {
				c.warn(c.warningEvent(pod, "Pod", "FailedMount",
					"MountVolume.SetUp failed for volume \"cfg\" : "+
						"references non-existent config key: app.yaml",
					"kubelet", round))
				c.after(3 * time.Minute)
			}
		},
	}
}
