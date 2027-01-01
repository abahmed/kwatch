package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// nodeLookalikeScenarios are pods that fail on their own on a node that
// also shows trouble: old address errors, a rate of network card or
// container runtime errors, a chronic garbage-collection event. The
// node's trouble is real, but nothing the pod reports is what it does.
func nodeLookalikeScenarios() []scenario {
	return []scenario{
		addressWaitThenOwnCrash(),
		rateBesideOwnCrash("node-nic-errors-beside-config-crash",
			"Error: invalid value for --mode: \"fast\"",
			kube.AttrNetErrorRate),
		rateBesideOwnCrash("node-nic-errors-beside-silent-crash",
			"", kube.AttrNetErrorRate),
		rateBesideOwnCrash("node-runtime-errors-beside-config-crash",
			"Error: invalid value for --mode: \"fast\"",
			kube.AttrRuntimeErrRate),
		gcFailedBesidePull("node-image-gc-failed-beside-pull-unauthorized",
			pullUnauthorized, "ImageGCFailed", imageGCMessage),
		gcFailedBesidePull("node-image-gc-failed-beside-pull-not-found",
			clusterRegistry+"/shop/service-a:3.4: not found",
			"ImageGCFailed", imageGCMessage),
		gcFailedBesidePull(
			"node-container-gc-failed-beside-pull-unauthorized",
			pullUnauthorized, "ContainerGCFailed",
			"rpc error: code = DeadlineExceeded desc = context deadline "+
				"exceeded"),
		nicErrorsCallsTimeOut(),
		gcFailedPullNoSpace(),
	}
}

// addressWaitThenOwnCrash: a pod waits two minutes for a pod address on
// n1, gets one, starts, and then crash-loops on a setting of its own
// that is missing. The node gave it its address: the sandbox errors are
// minutes old and the pod has run since.
func addressWaitThenOwnCrash() scenario {
	return scenario{
		expect: expectation{
			Name: "node-address-wait-then-own-crash",
			Description: "A pod waits for a pod address on a node, gets " +
				"one, starts and then crash-loops on a missing setting " +
				"of its own.",
			Root: "deployment/shop/app-a", Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(5 * time.Minute),
		},
		build: buildAddressWaitThenOwnCrash,
	}
}

func buildAddressWaitThenOwnCrash(c *cluster) {
	const message = "failed to create pod sandbox: rpc error: code = " +
		"Unknown desc = failed to setup network for sandbox: plugin " +
		"type=\"host-local\" failed (add): failed to allocate for range " +
		"0: no IP addresses available in range set: 10.244.1.1-10.244.1.254"
	const crash = "Error: required environment variable DATABASE_URL " +
		"is not set"
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "app-a", "registry.example.com/app-a:2", 1)
	other := c.deployment("shop", "api-service",
		"registry.example.com/api-service:3", 2)
	c.list(w.objects())
	c.list(other.objects())
	c.list(other.pod(0, "n1"), other.pod(1, "n2"))
	c.after(time.Minute)
	w.setReady(0)
	c.update(w.objects())
	created := c.now
	for round := int32(1); round <= 2; round++ {
		pod := w.pod(0, "n1", createdAt(created),
			gapPending(waiting("ContainerCreating", "")))
		c.update(pod)
		gapKubelet(c, pod, "FailedCreatePodSandBox", message, round)
		c.after(time.Minute)
	}
	for restarts := int32(1); restarts <= 8; restarts++ {
		c.update(w.pod(0, "n1", createdAt(created),
			crashLoop(1, "Error", crash, restarts)))
		c.after(time.Minute)
	}
}

// rateBesideOwnCrash: n1 reports a rate of errors (attr) for half an
// hour. A single-replica worker on n1 then crash-loops with msg,
// which says nothing of a call or of the runtime. Other pods on n1 run.
func rateBesideOwnCrash(name, msg, attr string) scenario {
	return scenario{
		expect: expectation{
			Name: name,
			Description: "A node reports a rate of errors while a " +
				"single-replica worker on it crash-loops with an error " +
				"of its own.",
			Root: "deployment/shop/worker", Tier: "notify", MaxMessages: 3,
			Unrelated:    []string{"node//n1"},
			MustNotBlame: []string{"node//n1"},
		},
		build: func(c *cluster) { buildRateBesideCrash(c, msg, attr) },
	}
}

func buildRateBesideCrash(c *cluster, msg, attr string) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	worker := c.deployment("shop", "worker",
		"registry.example.com/worker:9", 1)
	web := c.deployment("shop", "web", "registry.example.com/web:3", 2)
	c.list(worker.objects())
	c.list(web.objects())
	c.list(worker.pod(0, "n1"), web.pod(0, "n1"), web.pod(1, "n2"))
	c.after(30 * time.Minute)
	node := inventory.CoreID(kube.KindNode, "", c.n("n1"))
	for round := int32(1); round <= 10; round++ {
		c.emit(inventory.Observation{Kind: inventory.Observed,
			Source: "kubelet", At: c.now, Entity: node,
			Attributes: map[string]inventory.Value{
				attr: inventory.Number(5)}})
		if round > 4 {
			c.update(worker.pod(0, "n1",
				crashLoop(2, "Error", msg, round-4)))
			worker.setReady(0)
			c.update(worker.objects())
		}
		c.after(time.Minute)
	}
}

// pullUnauthorized is a registry refusing a pull for want of a login.
const pullUnauthorized = "failed to authorize: failed to fetch oauth " +
	"token: unexpected status from GET request to https://" +
	clusterRegistry + "/service/token: 401 Unauthorized"

// imageGCMessage is the kubelet's chronic report of an image filesystem
// with nothing it may free.
const imageGCMessage = "failed to garbage collect required amount of " +
	"images. Attempted to free 4294967296 bytes, but only found 0 bytes " +
	"eligible to free."

// gcFailedBesidePull: n1 reports a failed garbage collection now and
// then, and no DiskPressure. The replaced replica of service-a on n1
// cannot pull its image (cause); the replica on n2 runs from its
// cached image. Nothing the pull reports is about disk space.
func gcFailedBesidePull(name, cause, reason, message string) scenario {
	return scenario{
		expect: expectation{
			Name: name,
			Description: "A node reports a failed garbage collection " +
				"while a pod on it cannot pull its image for a reason " +
				"that is not disk space.",
			Root: "deployment/shop/service-a", Tier: "notify",
			MaxMessages:  3,
			MustNotBlame: []string{"node//n1"},
		},
		build: func(c *cluster) {
			buildGCFailedBesidePull(c, cause, reason, message)
		},
	}
}

func buildGCFailedBesidePull(c *cluster, cause, reason, message string) {
	n1 := c.node("n1", "zone-a")
	c.list(n1, c.node("n2", "zone-a"))
	w := c.deployment("shop", "service-a",
		clusterRegistry+"/shop/service-a:3.4", 2)
	c.list(w.objects())
	c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	c.after(10 * time.Minute)
	for n := range 8 {
		if n%3 == 0 {
			c.warn(c.warningEvent(n1, "Node", reason, message,
				"kubelet", int32(n+1)))
		}
		clusterPullFailure(c, w, 0, "n1", n, cause)
		c.after(40 * time.Second)
	}
}

// nicErrorsCallsTimeOut: n1 reports network card errors for half an
// hour, and the replicas of two workloads on it crash-loop on calls
// that time out, while their replicas on n2 run. The network of n1 is
// the cause.
func nicErrorsCallsTimeOut() scenario {
	return scenario{
		expect: expectation{
			Name: "node-nic-errors-calls-time-out",
			Description: "A node reports network card errors and the " +
				"pods of two workloads on it crash-loop on calls that " +
				"time out; their replicas elsewhere run.",
			Root: "node//n1", Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"deployment/shop/app-a",
				"deployment/shop/app-b", "node//n2"},
		},
		build: buildNICErrorsCallsTimeOut,
	}
}

func buildNICErrorsCallsTimeOut(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	apps := []*workload{
		c.deployment("shop", "app-a", "registry.example.com/app-a:4", 2),
		c.deployment("shop", "app-b", "registry.example.com/app-b:7", 2),
	}
	for _, w := range apps {
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	}
	c.after(30 * time.Minute)
	node := inventory.CoreID(kube.KindNode, "", c.n("n1"))
	const timeout = "Error: dial tcp 10.100.12.7:5432: i/o timeout"
	for round := int32(1); round <= 10; round++ {
		c.emit(inventory.Observation{Kind: inventory.Observed,
			Source: "kubelet", At: c.now, Entity: node,
			Attributes: map[string]inventory.Value{
				kube.AttrNetErrorRate: inventory.Number(5)}})
		for _, w := range apps {
			if round > 4 {
				c.update(w.pod(0, "n1",
					crashLoop(1, "Error", timeout, round-4)))
				w.setReady(1)
				c.update(w.objects())
			}
		}
		c.after(time.Minute)
	}
}

// gcFailedPullNoSpace: n1 cannot garbage-collect images, and the pull
// of the replaced replica on it fails because its disk is full. The
// node's disk is the cause.
func gcFailedPullNoSpace() scenario {
	return scenario{
		expect: expectation{
			Name: "node-image-gc-failed-pull-no-space",
			Description: "A node cannot garbage-collect images and a " +
				"pull on it fails with no space left on the device.",
			Root: "node//n1", Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"deployment/shop/service-a",
				"registry//" + clusterRegistry},
		},
		build: func(c *cluster) {
			buildGCFailedBesidePull(c, "failed to copy: write "+
				"/var/lib/containerd/io.containerd.content.v1.content/"+
				"ingest/5f1c/data: no space left on device",
				"ImageGCFailed", imageGCMessage)
		},
	}
}
