package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// initCrashCallsDownService: the init container of both replicas of a
// Deployment downloads from the model-builder Service and fails with
// "connection refused" naming the Service's address. The only pod of
// model-builder cannot pull its image, so it is listed as a not-ready
// endpoint and the Service has none ready. One cause, one incident: the
// model-builder Deployment. Neither the empty Service nor the waiting
// Deployment is a root of its own, whichever rule explains the init
// container at each look (it waits, then fails naming the address).
func initCrashCallsDownService() scenario {
	return scenario{
		expect: expectation{
			Name: "init-crash-calls-down-service",
			Description: "The init container of a Deployment fails " +
				"calling a Service whose only pod cannot pull its " +
				"image; one incident, rooted at the Service's " +
				"Deployment, for two hours.",
			Root: "deployment/shop/model-builder",
			Tier: "page", MaxMessages: 5, MaxPages: 2, Alone: true,
			MustNotBlame: []string{"node//n1", "node//n2",
				"service/shop/model-builder"},
			Tail: duration(10 * time.Minute),
		},
		build: buildInitCrashCallsDown,
	}
}

// modelBuilderAddress is the cluster address of the model-builder
// Service, which the failing init container prints.
const modelBuilderAddress = "10.96.0.40"

// initCallRefused is what the init container prints when the Service
// it downloads from refuses the connection.
const initCallRefused = "wget: can't connect to remote host (" +
	modelBuilderAddress + "): Connection refused\n" +
	"could not fetch model from builder"

func buildInitCrashCallsDown(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "service-a",
		"registry.example.com/service-a:6", 2)
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.InitContainers = []corev1.Container{{
			Name: "fetch-model", Image: "registry.example.com/fetch:2",
			Command: []string{"sh", "-c"},
			Args: []string{"wget -O /data/model http://" +
				c.n("model-builder") + "/api/model"},
		}}
	})
	c.list(w.objects())
	builderNotReady(c)
	born := createdAt(c.start)
	pods := []*corev1.Pod{w.pod(0, "n1", born), w.pod(1, "n2", born)}
	c.list(pods[0], pods[1], clusterService(c, "shop", "service-a", 8080),
		trafficSlice(c, "service-a", pods...),
		trafficIngress(c, "service-a", ""))
	c.after(time.Minute)
	backoff := 10 * time.Second
	for restarts := int32(1); c.now.Before(c.start.Add(2 * time.Hour)); {
		initCrashTurn(c, w, restarts, initCallRefused)
		c.after(backoff)
		backoff = min(2*backoff, 5*time.Minute)
		restarts++
	}
}

// builderNotReady lists the model-builder Service at its cluster
// address, its only pod unable to pull its image and listed as a
// not-ready endpoint.
func builderNotReady(c *cluster) {
	b := c.deployment("shop", "model-builder",
		"registry.example.com/model-builder:9", 1)
	b.setReady(0)
	c.list(b.objects())
	pod := b.pod(0, "n2", waiting("ImagePullBackOff",
		"Back-off pulling image model-builder:9"))
	service := clusterService(c, "shop", "model-builder", 80)
	service.Spec.ClusterIP = modelBuilderAddress
	slice := trafficSlice(c, "model-builder", pod)
	slice.Endpoints[0].Conditions.Ready = boolPtr(false)
	c.list(pod, service, slice)
}

// crashLoopPodReplaced: the only pod of a routed Deployment crash-loops
// for an hour (its image is built for another architecture), and its
// Service has no ready endpoint. Then the pod is replaced on another
// node and goes on crash-looping. The Service's empty endpoints are the
// Deployment's failure all along: the replacement, while the new pod
// has no finding yet, does not make the Service an incident of its own.
func crashLoopPodReplaced() scenario {
	return scenario{
		expect: expectation{
			Name: "crash-loop-pod-replaced-keeps-service",
			Description: "The only pod of a routed Deployment crash-loops " +
				"for an hour, is replaced on another node and goes on " +
				"crash-looping; its Service stays in the Deployment's " +
				"incident.",
			Root: "deployment/shop/warehouse", Tier: "page",
			MaxMessages: 4, Alone: true,
			MustNotBlame: []string{"node//n1", "node//n2",
				"service/shop/warehouse"},
			Tail: duration(10 * time.Minute),
		},
		build: buildCrashLoopPodReplaced,
	}
}

// execFormatError is what a binary built for another architecture
// prints.
const execFormatError = "exec /usr/bin/sh: exec format error"

func buildCrashLoopPodReplaced(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "warehouse",
		"registry.example.com/warehouse:2", 1)
	w.setReady(0)
	c.list(w.objects())
	old := w.pod(0, "n1", crashLoop(255, "Error", execFormatError, 1))
	c.list(old, clusterService(c, "shop", "warehouse", 8080),
		trafficUnreadySlice(c, "warehouse", old),
		trafficIngress(c, "warehouse", ""))
	restarts := crashPodFor(c, w, 0, "n1", 1, time.Hour)
	c.remove(old, last(c, c.node("n1", "zone-a")))
	fresh := w.pod(1, "n2", createdAt(c.now),
		waiting("ContainerCreating", ""))
	c.create(fresh)
	c.update(trafficUnreadySlice(c, "warehouse", fresh))
	c.after(30 * time.Second)
	crashPodFor(c, w, 1, "n2", restarts, 40*time.Minute)
}

// crashPodFor crash-loops pod i of w on node for span, starting at
// restarts, with the back-off growing to five minutes. It returns the
// next restart count.
func crashPodFor(
	c *cluster, w *workload, i int, node string, restarts int32,
	span time.Duration,
) int32 {
	end := c.now.Add(span)
	backoff := 10 * time.Second
	for ; c.now.Before(end); restarts++ {
		c.update(w.pod(i, node, crashLoop(255, "Error", execFormatError,
			restarts)))
		c.after(backoff)
		backoff = min(2*backoff, 5*time.Minute)
	}
	return restarts
}
