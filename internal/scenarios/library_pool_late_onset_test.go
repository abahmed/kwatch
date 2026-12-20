package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// poolLateOnsetScenarios are node pools that start failing long after
// workloads on them were already failing for reasons of their own.
func poolLateOnsetScenarios() []scenario {
	return []scenario{oldFailuresBeforePoolFails()}
}

// latePool is the node pool of the late-onset scenario.
const latePool = "np1"

// oldFailuresBeforePoolFails: service-a cannot pull its image because
// the pull Secret it names does not exist, and worker crash-loops on a
// start error of its own; both are told about for two hours. Then the
// node they run on drains, their pods are recreated on another node of
// the same pool, and that node and one more run out of pod addresses,
// so new pods of other workloads cannot start. Another pool stays
// healthy. The pool explains the new pods, not the two failures that
// began two hours before it failed.
func oldFailuresBeforePoolFails() scenario {
	return scenario{
		expect: expectation{
			Name: "old-failures-before-pool-fails",
			Description: "Two workloads fail on their own for two " +
				"hours; then their node drains and two nodes of the " +
				"same pool run out of pod addresses.",
			Root: "secret/web/regcred", Tier: "notify",
			OtherRoots: []string{"deployment/web/worker",
				"nodepool//" + latePool},
			MaxMessages: 3, Alone: true,
			Tail: duration(10 * time.Minute),
			MustNotBlame: []string{
				"node//n1", "node//n2", "deployment/web/api-service",
				"deployment/web/job-runner", "deployment/web/report",
			},
		},
		build: buildOldFailuresBeforePoolFails,
	}
}

// lateOnsetStartLine is worker's own start error.
const lateOnsetStartLine = "Error: config: required key QUEUE_URL " +
	"is not set"

// latePoolNode is a node of latePool in zone.
func latePoolNode(c *cluster, name, zone string) *corev1.Node {
	node := c.node(name, zone)
	node.Labels["karpenter.sh/nodepool"] = latePool
	return node
}

// pullRefused is replica i of w on node, created at born, whose pull is
// refused for want of a login; odd attempts are in back-off.
func pullRefused(
	c *cluster, w *workload, i int, node string, born time.Time,
	attempt int,
) *corev1.Pod {
	image := w.deployment.Spec.Template.Spec.Containers[0].Image
	state := waiting("ErrImagePull", "failed to pull and unpack image \""+
		image+"\": "+loginAnswer)
	if attempt%2 == 1 {
		state = waiting("ImagePullBackOff",
			"Back-off pulling image \""+image+"\"")
	}
	pod := w.pod(i, node, startedNow, state)
	pod.CreationTimestamp = metav1.NewTime(born)
	pod.Status.StartTime = &pod.CreationTimestamp
	return pod
}

// lateOnsetFailures updates the pods of both failing workloads.
func lateOnsetFailures(
	c *cluster, pull, crash *workload, i int, nodes [2]string,
	born time.Time, attempt int,
) {
	pod := pullRefused(c, pull, i, nodes[0], born, attempt)
	c.update(pod)
	if attempt%2 == 0 {
		image := pull.deployment.Spec.Template.Spec.Containers[0].Image
		c.warn(c.warningEvent(pod, "Pod", "Failed",
			"Failed to pull image \""+image+"\": "+loginAnswer,
			"kubelet", int32(attempt/2+1)))
	}
	c.update(crash.pod(i, nodes[1], crashLoop(1, "Error",
		lateOnsetStartLine, int32(attempt+3))))
}

func buildOldFailuresBeforePoolFails(c *cluster) {
	c.list(latePoolNode(c, "n1", "zone-a"), latePoolNode(c, "n2", "zone-b"),
		latePoolNode(c, "n3", "zone-c"))
	for i, zone := range []string{"zone-a", "zone-b"} {
		other := c.node("n"+itoa(i+4), zone)
		other.Labels["karpenter.sh/nodepool"] = "np2"
		c.list(other)
	}
	pull := loginApp(c, "web", "service-a", "regcred")
	setReplicas(pull, 1)
	crash := c.deployment("web", "worker", "registry.example.com/worker:2", 1)
	for _, w := range []*workload{pull, crash} {
		w.setReady(0)
		c.list(w.objects())
	}
	born := c.now
	for attempt := range 24 {
		lateOnsetFailures(c, pull, crash, 0, [2]string{"n1", "n1"}, born,
			attempt)
		c.after(5 * time.Minute)
	}
	moved := drainLateNode(c, pull, crash)
	addressesRunOut(c, pull, crash, moved)
}

// drainLateNode cordons n1 and recreates both failing pods elsewhere in
// the pool: new pods, new names. It returns when they were created.
func drainLateNode(c *cluster, pull, crash *workload) time.Time {
	n1 := last(c, latePoolNode(c, "n1", "zone-a"))
	n1.Spec.Unschedulable = true
	n1.Spec.Taints = []corev1.Taint{{
		Key: "node.kubernetes.io/unschedulable", Effect: "NoSchedule",
	}}
	c.update(n1)
	c.after(30 * time.Second)
	moved := c.now
	lateOnsetFailures(c, pull, crash, 1, [2]string{"n3", "n3"}, moved, 0)
	c.after(30 * time.Second)
	c.remove(last(c, pull.pod(0, "n1")), last(c, crash.pod(0, "n1")))
	c.after(time.Minute)
	return moved
}

// addressesRunOut fills n2, n3 and n4 with new pods of three workloads that
// cannot get an address, while both old failures go on.
func addressesRunOut(c *cluster, pull, crash *workload, moved time.Time) {
	var works []*workload
	for _, name := range []string{"api-service", "report", "job-runner"} {
		w := c.deployment("web", name, "registry.example.com/"+name+":1", 2)
		w.setReady(0)
		c.create(w.objects())
		works = append(works, w)
	}
	born := c.now
	for round := range 8 {
		for _, w := range works {
			for j, node := range []string{"n2", "n3"} {
				pod := w.pod(j, node, startedNow, waiting(
					"ContainerCreating", ""))
				pod.CreationTimestamp = metav1.NewTime(born)
				c.update(pod)
				event := c.warningEvent(pod, "Pod",
					"FailedCreatePodSandBox", ipExhaustedMessage,
					"kubelet", int32(round+1))
				event.InvolvedObject.UID = pod.UID
				c.warn(event)
			}
		}
		lateOnsetFailures(c, pull, crash, 1, [2]string{"n3", "n3"}, moved,
			round+1)
		c.after(2 * time.Minute)
	}
}
