package scenarios

import (
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// churnNS and churnImage name the workloads of the expected-churn
// scenarios.
const (
	churnNS    = "web"
	churnImage = "registry.internal/web:1"
)

// expectedChurnScenarios are the routine ways a cluster takes pods away:
// a scale-down, a rolling update, a node consolidated or reclaimed. The
// pods being stopped fail probes and report kills; the replacements
// start within the normal time. None of it needs a person. Their twins
// where the service is really left without a ready replica still do.
func expectedChurnScenarios() []scenario {
	return []scenario{
		scaleDownTerminatingProbes(), rollingUpdateTerminatingProbes(),
		karpenterConsolidationQuiet(), autoscalerScaleDownQuiet(),
		spotInterruptionQuiet(), scaleDownLeavesNoReady(),
		spotInterruptionNoCapacity(),
	}
}

// churnPool lists three nodes and a routed Deployment of replicas
// replicas, spread over n1 and n2, then lets half an hour pass. Each
// tune runs on the workload before it is listed.
func churnPool(
	c *cluster, replicas int32, tune ...func(*workload),
) *workload {
	for _, n := range []string{"n1", "n2", "n3"} {
		c.list(c.node(n, "zone-a"))
	}
	w := c.deployment(churnNS, "api", churnImage, replicas)
	for _, t := range tune {
		t(w)
	}
	c.list(w.objects())
	pods := make([]*corev1.Pod, 0, replicas)
	for i := range int(replicas) {
		pods = append(pods, w.pod(i, "n"+itoa(i%2+1)))
	}
	for _, p := range pods {
		c.list(p)
	}
	c.list(clusterService(c, churnNS, "api", 8080),
		clusterSlice(c, churnNS, "api", pods...))
	c.after(30 * time.Minute)
	return w
}

// stopping turns a pod into one the kubelet is stopping: marked for
// deletion, no longer ready.
func stopping(c *cluster, pod *corev1.Pod) {
	notReady(c, pod)
	now := metav1.NewTime(c.now)
	grace := int64(30)
	pod.DeletionTimestamp = &now
	pod.DeletionGracePeriodSeconds = &grace
}

// stopNoise delivers what a pod being stopped reports: a failed
// readiness probe, a failed liveness probe and the kill.
func stopNoise(c *cluster, pod *corev1.Pod) {
	for _, kind := range []string{"Readiness", "Liveness"} {
		ev := c.warningEvent(pod, "Pod", "Unhealthy",
			kind+" probe failed: dial tcp 10.244.0.9:8080: "+
				"connect: connection refused", "kubelet", 3)
		ev.InvolvedObject.FieldPath = "spec.containers{app}"
		c.warn(ev)
	}
	kill := c.warningEvent(pod, "Pod", "Killing",
		"Stopping container app", "kubelet", 1)
	kill.InvolvedObject.FieldPath = "spec.containers{app}"
	c.warn(kill)
}

// scaleDownTerminatingProbes: an autoscaler scales a Deployment from six
// replicas to two. The four pods it stops fail their probes and are
// killed while they shut down, then are gone. The two that stay never
// stop serving. Nothing is said.
func scaleDownTerminatingProbes() scenario {
	return scenario{
		expect: expectation{
			Name: "scale-down-terminating-probes-quiet",
			Description: "A Deployment scales from six replicas to two; " +
				"the four pods being stopped fail readiness and " +
				"liveness probes and are killed.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			w := churnPool(c, 6)
			d := w.deployment.DeepCopy()
			two := int32(2)
			d.Spec.Replicas = &two
			w.deployment = d
			w.setReady(2)
			c.update(w.objects())
			for i := 2; i < 6; i++ {
				pod := w.pod(i, "n"+itoa(i%2+1), stopping)
				c.update(pod)
				stopNoise(c, pod)
			}
			c.after(30 * time.Second)
			for i := 2; i < 6; i++ {
				c.remove(w.pod(i, "n"+itoa(i%2+1)))
			}
			c.after(10 * time.Minute)
		},
	}
}

// rollingUpdateTerminatingProbes: a rolling update replaces three
// replicas one at a time. Each old pod fails its probes and is killed as
// it stops, after its replacement is ready. Nothing is said.
func rollingUpdateTerminatingProbes() scenario {
	return scenario{
		expect: expectation{
			Name: "rolling-update-terminating-probes-quiet",
			Description: "A Deployment rolls out a new image one pod " +
				"at a time; each old pod fails probes while it stops.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			w := churnPool(c, 3)
			old := w.replicaSet
			oldPods := make([]*corev1.Pod, 3)
			for i := range oldPods {
				oldPods[i] = w.pod(i, "n"+itoa(i%2+1))
			}
			next := w.rollout(func(s *corev1.PodSpec) {
				s.Containers[0].Image = "registry.internal/web:2"
			})
			c.update(w.deployment)
			c.create(next)
			for i := range oldPods {
				fresh := w.pod(i, "n3", startedNow, notReady)
				c.create(fresh)
				c.after(20 * time.Second)
				c.update(w.pod(i, "n3", startedNow))
				gone := oldPods[i].DeepCopy()
				stopping(c, gone)
				c.update(gone)
				stopNoise(c, gone)
				c.after(30 * time.Second)
				c.remove(gone)
			}
			w.setReady(3)
			c.update(w.objects())
			old.Spec.Replicas, old.Status = new(int32), appsv1.ReplicaSetStatus{}
			c.update(old)
			c.after(10 * time.Minute)
		},
	}
}

// taintNode cordons the node with one taint, as a node lifecycle
// component does before it removes the node.
func taintNode(c *cluster, name, key string, effect corev1.TaintEffect) {
	node := last(c, c.node(name, "zone-a"))
	node.Spec.Unschedulable = true
	node.Spec.Taints = append(node.Spec.Taints,
		corev1.Taint{Key: key, Effect: effect})
	c.update(node)
}

// moveReplica stops replica i on from and starts its replacement on to,
// ready after warm.
func moveReplica(
	c *cluster, w *workload, i int, from, to string, warm time.Duration,
) {
	old := w.pod(i, from, stopping)
	c.update(old)
	stopNoise(c, old)
	c.after(20 * time.Second)
	c.remove(w.pod(i, from))
	w.setReady(2)
	c.update(w.objects())
	fresh := w.pod(i+10, to, startedNow, notReady)
	c.create(fresh)
	c.after(warm)
	c.update(w.pod(i+10, to, startedNow))
	w.setReady(3)
	c.update(w.objects())
}

// consolidateNode removes node n2 the way a node lifecycle component does:
// it taints and cordons the node, moves the replica it holds to n3 and
// deletes the node.
func consolidateNode(c *cluster, key string) {
	w := churnPool(c, 3)
	taintNode(c, "n2", key, corev1.TaintEffectNoSchedule)
	c.after(10 * time.Second)
	moveReplica(c, w, 1, "n2", "n3", 20*time.Second)
	c.after(time.Minute)
	c.remove(last(c, c.node("n2", "zone-a")))
	c.after(10 * time.Minute)
}

// karpenterConsolidationQuiet: Karpenter consolidates n2 into n3. The
// node gets its disrupted taint, the replica on it is evicted (failing
// its probes as it stops) and is ready on n3 half a minute later; the
// node is deleted. Nothing is said.
func karpenterConsolidationQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "karpenter-consolidation-quiet",
			Description: "A node is tainted karpenter.sh/disrupted, its " +
				"replica is evicted and ready on another node within " +
				"half a minute, and the node is deleted.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) { consolidateNode(c, "karpenter.sh/disrupted") },
	}
}

// autoscalerScaleDownQuiet: the cluster autoscaler removes the
// under-used n2: it taints the node ToBeDeletedByClusterAutoscaler,
// evicts the replica and deletes the node. Nothing is said.
func autoscalerScaleDownQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "autoscaler-scale-down-quiet",
			Description: "A node is tainted ToBeDeletedByClusterAutoscaler, " +
				"its replica is evicted and ready on another node " +
				"within half a minute, and the node is deleted.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			consolidateNode(c, "ToBeDeletedByClusterAutoscaler")
		},
	}
}

// spotInterrupt reclaims n2 as the cloud does: the termination handler
// taints it, the kubelet stops reporting, the node controller marks it
// unreachable and the pod it held is lost. It returns the lost pod's
// index in the Deployment.
func spotInterrupt(c *cluster, w *workload) {
	taintNode(c, "n2", "aws-node-termination-handler/spot-itn",
		corev1.TaintEffectNoSchedule)
	c.after(2 * time.Minute)
	nodeLose(c, c.node("n2", "zone-a"))
	lost := w.pod(1, "n2")
	g10Lost(c, lost)
	c.update(lost)
	w.setReady(2)
	c.update(w.objects())
	c.after(time.Minute)
	c.remove(lost, last(c, c.node("n2", "zone-a")))
}

// spotInterruptionQuiet: a spot node gets its interruption taint, goes
// unreachable and is removed. The replica it held is replaced on n3 and
// ready three minutes later. Nothing is said.
func spotInterruptionQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "spot-interruption-reschedules-quiet",
			Description: "A spot node is tainted for interruption, goes " +
				"unreachable and is removed; its replica is ready on " +
				"another node three minutes later.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			w := churnPool(c, 3)
			spotInterrupt(c, w)
			fresh := w.pod(11, "n3", startedNow, notReady)
			c.create(fresh)
			c.after(3 * time.Minute)
			c.update(w.pod(11, "n3", startedNow))
			w.setReady(3)
			c.update(w.objects())
			c.after(10 * time.Minute)
		},
	}
}

// spotInterruptionNoCapacity: the same interruption, but the cloud has
// no capacity: the replacement stays Pending for twenty minutes while
// the Deployment has one replica fewer. A person must hear of it.
func spotInterruptionNoCapacity() scenario {
	return scenario{
		expect: expectation{
			Name: "spot-interruption-no-capacity-told",
			Description: "A spot node is interrupted and removed; the " +
				"replacement pod stays unschedulable for twenty " +
				"minutes.",
			Root: "node//n2", Tier: "notify", MaxMessages: 3,
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			w := churnPool(c, 3)
			spotInterrupt(c, w)
			pending := w.pod(11, "", pendingUnscheduled(waveNoRoom))
			c.create(pending)
			c.after(20 * time.Minute)
		},
	}
}

// scaleDownLeavesNoReady: a scale-down from two replicas to one. The
// replica that stays cannot take the whole load and fails its readiness
// probe for fifteen minutes, so the routed Service has no ready
// endpoint. This is an outage, not churn.
func scaleDownLeavesNoReady() scenario {
	return scenario{
		expect: expectation{
			Name: "scale-down-leaves-no-ready-replica",
			Description: "A routed Deployment scales from two replicas " +
				"to one and the replica left fails its readiness probe " +
				"for fifteen minutes.",
			Root: "deployment/web/api", Tier: "page", MaxMessages: 3,
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			w := churnPool(c, 2, withReadinessProbe)
			c.list(g17Ingress(c, churnNS, "api", "api"))
			one := int32(1)
			d := w.deployment.DeepCopy()
			d.Spec.Replicas = &one
			w.deployment = d
			gone := w.pod(1, "n2", stopping)
			c.update(gone)
			stopNoise(c, gone)
			c.after(20 * time.Second)
			c.remove(w.pod(1, "n2"))
			sick := w.pod(0, "n1", notReady)
			c.update(sick)
			w.setReady(0)
			c.update(w.objects())
			c.update(clusterSlice(c, churnNS, "api"))
			for range 5 {
				ev := c.warningEvent(sick, "Pod", "Unhealthy",
					"Readiness probe failed: HTTP probe failed with "+
						"statuscode: 503", "kubelet", 30)
				ev.InvolvedObject.FieldPath = "spec.containers{app}"
				c.warn(ev)
				c.after(3 * time.Minute)
			}
		},
	}
}

// withReadinessProbe gives the container an HTTP readiness probe, on
// the Deployment and on its ReplicaSet so the pods carry it too.
func withReadinessProbe(w *workload) {
	probe := &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
			Path: "/ready", Port: intstr.FromInt(8080)}},
		PeriodSeconds: 10, FailureThreshold: 3,
	}
	w.deployment.Spec.Template.Spec.Containers[0].ReadinessProbe = probe
	w.replicaSet.Spec.Template.Spec.Containers[0].ReadinessProbe = probe
}
