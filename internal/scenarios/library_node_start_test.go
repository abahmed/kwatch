package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// nodeStartScenarios are nodes started in the morning: what fails
// together while they come up is not one story.
func nodeStartScenarios() []scenario {
	return []scenario{nodeStartUnrelatedStuck()}
}

// nodeStartApps are the services of namespace dev that start on the
// morning's nodes; svc-1 is the one released meanwhile.
var nodeStartApps = []string{"app-a", "app-b", "app-c", "app-d",
	"svc-1"}

// nodeStartUnrelatedStuck: the nodes are off in the morning, so every
// pod waits for one; a GitOps controller releases one service of
// namespace dev meanwhile. Two nodes start: the services of dev run at
// once, but a controller of namespace secrets on the same node never
// passes its readiness probe. The wait was one story and it ended; the
// controller's failure is its own, and its incident carries none of
// the services of dev, nor the release.
func nodeStartUnrelatedStuck() scenario {
	notBlamed := []string{"node//s1", "node//s2", "node//n0"}
	for _, app := range nodeStartApps {
		notBlamed = append(notBlamed, "deployment/dev/"+app)
	}
	return scenario{
		expect: expectation{
			Name: "node-start-unrelated-stuck",
			Description: "Every pod waits for the nodes to start; " +
				"one service is released meanwhile. When they start " +
				"the services run, but a controller of another " +
				"namespace on the same node never becomes ready.",
			Root: "deployment/secrets/cert-controller", Tier: "notify",
			OtherRoots:  []string{"scheduling//" + nodeStartAffinity},
			MaxMessages: 3, MustNotBlame: notBlamed,
			Tail: duration(20 * time.Minute),
		},
		build: buildNodeStart,
	}
}

func buildNodeStart(c *cluster) {
	c.list(c.node("n0", "zone-a"))
	var pool []*workload
	for _, app := range nodeStartApps {
		w := c.deployment("dev", app, "registry.example.com/"+app+":2.8",
			1)
		w.setReady(0)
		c.list(w.objects())
		c.list(w.pod(0, "", pendingUnscheduled(nodeStartWait)))
		pool = append(pool, w)
	}
	stuck := nodeStartController(c)
	c.after(4 * time.Minute)
	nodeStartRelease(c, pool[len(pool)-1])
	c.after(time.Minute)
	born := c.now
	for _, name := range []string{"s1", "s2"} {
		c.create(poolNode(c, name, born))
	}
	for i, w := range pool {
		c.update(w.pod(0, nodeStartNode(i), startedNow))
		w.setReady(1)
		c.update(w.objects())
	}
	c.update(stuck.pod(0, "s1", createdAt(born), notReadySince(born)))
	for count := int32(5); count <= 60; count += 5 {
		c.after(2 * time.Minute)
		nodeStartUnready(c, stuck, count)
	}
}

// nodeStartWait is what the scheduler says while the nodes are off.
const nodeStartWait = "0/1 nodes are available: 1 node(s) " +
	nodeStartAffinity + "."

// nodeStartAffinity is the scheduler's reason, which roots the wait.
const nodeStartAffinity = "didn't match Pod's node affinity"

// nodeStartNode places every service but one on s1, beside the
// controller.
func nodeStartNode(i int) string {
	if i == 1 {
		return "s2"
	}
	return "s1"
}

// nodeStartRelease is the GitOps controller rolling w out to a new
// image while its pod waits for a node.
func nodeStartRelease(c *cluster, w *workload) {
	old := w.pod(0, "", pendingUnscheduled(nodeStartWait))
	rs := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/svc-1:2.9"
	})
	at := metav1.NewTime(c.now)
	w.deployment.ManagedFields = []metav1.ManagedFieldsEntry{{
		Manager: "argocd-controller", Time: &at,
		Operation: metav1.ManagedFieldsOperationUpdate,
	}}
	c.update(w.deployment)
	c.create(rs)
	c.remove(old)
	c.create(w.pod(0, "", pendingUnscheduled(nodeStartWait)))
}

// nodeStartController lists the controller of namespace secrets,
// whose pod waits for its node; on s1 it runs but answers its
// readiness probe with 500.
func nodeStartController(c *cluster) *workload {
	w := c.deployment("secrets", "cert-controller",
		"registry.example.com/cert-controller:0.9", 1)
	probe := &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
			Path: "/readyz", Port: intstr.FromInt(8081)}},
		PeriodSeconds: 5, FailureThreshold: 3,
	}
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.Containers[0].ReadinessProbe = probe
	})
	w.setReady(0)
	c.list(w.objects())
	c.list(w.pod(0, "", pendingUnscheduled(nodeStartWait)))
	return w
}

// nodeStartUnready records the controller's failed readiness probes.
func nodeStartUnready(c *cluster, w *workload, count int32) {
	pod := w.pod(0, "s1")
	event := c.warningEvent(pod, "Pod", "Unhealthy",
		"Readiness probe failed: HTTP probe failed with statuscode: 500",
		"kubelet", count)
	event.InvolvedObject.FieldPath = "spec.containers{app}"
	c.warn(event)
}
