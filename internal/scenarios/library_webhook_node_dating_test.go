package scenarios

import (
	"time"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// webhookNodeDatingScenarios are webhooks named by their own failed
// calls, drains dated from their own taint, a silent pool whose pods
// were only marked, and DaemonSet pods a taint keeps on purpose.
func webhookNodeDatingScenarios() []scenario {
	return []scenario{
		webhookFailsBesideSlowerHook(), scaleDownNodeLostQuiet(),
		kubeletsSilentPodsMarkedQuiet(), daemonPodKeptByTaintQuiet(),
	}
}

// webhookFailsBesideSlowerHook: one validating configuration holds two
// webhooks. audit.guard.example.com answers every call in under a
// second and is the slower one; every call to deny.guard.example.com is
// refused at once and it fails closed, so a Deployment cannot create
// its pods. The incident names the webhook that fails, by its own share
// of calls, and never says the healthy one fails.
func webhookFailsBesideSlowerHook() scenario {
	return scenario{
		expect: expectation{
			Name: "webhook-fails-beside-a-slower-hook",
			Description: "One of two webhooks of a configuration " +
				"refuses every call and fails closed while the other, " +
				"slower one answers; a Deployment cannot create pods.",
			Root: "validatingwebhookconfiguration//admission-guard",
			Tier: "page", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/cart", "node//n1"},
		},
		build: buildWebhookFailsBesideSlowerHook,
	}
}

// guardHooks is the two-webhook configuration, both failing closed and
// served by guard/check.
func guardHooks(c *cluster) *admissionv1.ValidatingWebhookConfiguration {
	config := clusterValidatingHook(c, "admission-guard",
		"audit.guard.example.com", "guard", "check")
	second := *config.Webhooks[0].DeepCopy()
	second.Name = "deny.guard.example.com"
	config.Webhooks = append(config.Webhooks, second)
	return config
}

// guardLoad is one round of the configuration's call statistics as the
// prober writes them: the slowest webhook and its latency, and the
// webhook that fails the largest share of its own calls.
func guardLoad(c *cluster) {
	c.emit(inventory.Observation{
		Kind: inventory.Observed, Source: "webhook-metrics", At: c.now,
		Entity: inventory.CoreID(kube.KindValidatingHook, "",
			"admission-guard"),
		Attributes: map[string]inventory.Value{
			kube.AttrWebhookP99:   inventory.Number(900),
			kube.AttrWebhookCalls: inventory.Number(120),
			kube.AttrWebhookSlowest: inventory.Text(
				"audit.guard.example.com"),
			kube.AttrWebhookClosedShare: inventory.Number(100),
			kube.AttrWebhookClosedHook: inventory.Text(
				"deny.guard.example.com"),
			kube.AttrWebhookOpenShare: inventory.Number(0),
		},
	})
}

func buildWebhookFailsBesideSlowerHook(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	backend := c.deployment("guard", "check",
		"registry.example.com/guard-check:2.1", 2)
	admissionServes(backend, 443)
	c.list(backend.objects())
	pods := []*corev1.Pod{backend.pod(0, "n1"), backend.pod(1, "n2")}
	c.list(pods[0], pods[1])
	c.list(clusterService(c, "guard", "check", 443))
	c.list(admissionSlice(c, "guard", "check", 443, pods...))
	c.list(guardHooks(c))
	app := c.deployment("shop", "cart", "registry.example.com/cart:4", 3)
	c.list(app.objects())
	c.list(app.pod(0, "n1"), app.pod(1, "n2"), app.pod(2, "n1"))
	c.after(5 * time.Minute)
	setReplicas(app, 5)
	app.setReady(3)
	c.update(app.objects())
	message := "Internal error occurred: failed calling webhook " +
		"\"deny.guard.example.com\": failed to call webhook: Post " +
		"\"https://" + c.n("check") + "." + c.n("guard") +
		".svc:443/deny?timeout=10s\": dial tcp 10.96.0.40:443: " +
		"connect: connection refused"
	for range 8 {
		guardLoad(c)
		admissionFailedCreates(c, []*workload{app}, message, 1, 0)
		c.after(30 * time.Second)
	}
}

// scaleDownNodeLostQuiet: the cluster autoscaler removes n2 the way it
// does by default, without a cordon: it taints the node, evicts the
// replica, which is ready on n3 half a minute later, and terminates
// the instance. The kubelet stops reporting, the node lifecycle
// controller adds its unreachable taints beside the removal taint a few
// seconds later, and the node object is deleted four minutes on. The
// silent node is the scale-down: nothing is said.
func scaleDownNodeLostQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "autoscaler-scale-down-node-lost-quiet",
			Description: "A node tainted ToBeDeletedByClusterAutoscaler " +
				"is drained, stops reporting when its instance is " +
				"terminated, gets the unreachable taints and is " +
				"deleted four minutes later.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: buildScaleDownNodeLost,
	}
}

func buildScaleDownNodeLost(c *cluster) {
	w := churnPool(c, 3)
	node := last(c, c.node("n2", "zone-a"))
	node.Spec.Taints = append(node.Spec.Taints, corev1.Taint{
		Key: "ToBeDeletedByClusterAutoscaler", Value: "1790000000",
		Effect: corev1.TaintEffectNoSchedule})
	c.update(node)
	c.after(10 * time.Second)
	moveReplica(c, w, 1, "n2", "n3", 20*time.Second)
	c.after(time.Minute)
	lost := last(c, c.node("n2", "zone-a"))
	setNodeCondition(lost, corev1.NodeReady, corev1.ConditionUnknown,
		"NodeStatusUnknown", "Kubelet stopped posting node status.", c.now)
	c.update(lost)
	c.after(5 * time.Second)
	lost = last(c, c.node("n2", "zone-a"))
	lost.Spec.Taints = append(lost.Spec.Taints,
		corev1.Taint{Key: "node.kubernetes.io/unreachable",
			Effect: corev1.TaintEffectNoSchedule},
		corev1.Taint{Key: "node.kubernetes.io/unreachable",
			Effect: corev1.TaintEffectNoExecute})
	c.update(lost)
	c.after(4 * time.Minute)
	c.remove(last(c, c.node("n2", "zone-a")))
	c.after(10 * time.Minute)
}

// kubeletsSilentPodsMarkedQuiet: every kubelet stops reporting in the
// same minute, as when the path to the API server drops. The node
// lifecycle controller marks every pod not Ready and leaves its
// containers ready, as the kubelets last said; the kubelets report
// again three minutes later. Nothing on the nodes was seen to fail, so
// the pool's silence is held and nothing is said.
func kubeletsSilentPodsMarkedQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "kubelets-silent-pods-marked-quiet",
			Description: "Every kubelet stops reporting for three " +
				"minutes; the controller marks the pods not Ready " +
				"while their containers stay ready.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: buildKubeletsSilentPodsMarked,
	}
}

// markedNotReady is what the node lifecycle controller writes on a pod
// of a node that stopped reporting: Ready is False, and
// ContainersReady keeps what the kubelet last reported.
func markedNotReady(c *cluster, pod *corev1.Pod) {
	for i := range pod.Status.Conditions {
		if pod.Status.Conditions[i].Type == corev1.PodReady {
			pod.Status.Conditions[i].Status = corev1.ConditionFalse
			pod.Status.Conditions[i].LastTransitionTime =
				metav1.NewTime(c.now)
		}
	}
}

func buildKubeletsSilentPodsMarked(c *cluster) {
	w := churnPool(c, 3)
	nodes := []string{"n1", "n2", "n3"}
	for _, name := range nodes {
		nodeLose(c, c.node(name, "zone-a"))
	}
	c.after(40 * time.Second)
	for i := range 3 {
		c.update(w.pod(i, "n"+itoa(i%2+1), markedNotReady))
	}
	w.setReady(0)
	c.update(w.objects())
	c.after(140 * time.Second)
	for _, name := range nodes {
		nodeRecover(c, c.node(name, "zone-a"))
	}
	c.after(10 * time.Second)
	for i := range 3 {
		c.update(w.pod(i, "n"+itoa(i%2+1)))
	}
	w.setReady(3)
	c.update(w.objects())
	c.after(15 * time.Minute)
}

// daemonPodKeptByTaintQuiet: n2 is given a NoSchedule taint for a
// dedicated pool after the agent's pod started there. The DaemonSet
// controller counts the node as misscheduled and leaves the pod: a
// NoSchedule taint evicts nothing. Nothing is said.
func daemonPodKeptByTaintQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "daemonset-pod-kept-by-noschedule-taint-quiet",
			Description: "A node gets a NoSchedule taint the DaemonSet " +
				"does not tolerate; its status counts the node as " +
				"misscheduled while the controller keeps the pod.",
			Quiet: true, Tail: duration(time.Hour),
		},
		build: buildDaemonPodKeptByTaint,
	}
}

func buildDaemonPodKeptByTaint(c *cluster) {
	n2 := c.node("n2", "zone-a")
	c.list(c.node("n1", "zone-a"), n2)
	labels := map[string]string{"app": "agent"}
	ds := &appsv1.DaemonSet{
		ObjectMeta: c.meta("monitoring", "agent"),
		Spec: appsv1.DaemonSetSpec{
			Template: podTemplate(labels, "registry.example.com/agent:1"),
		},
	}
	ds.Generation, ds.Status.ObservedGeneration = 1, 1
	setAgentCounts(ds, 2, 2)
	c.list(ds, agentPod(c, ds, "n1"), agentPod(c, ds, "n2"))
	c.after(10 * time.Minute)
	tainted := last(c, n2)
	tainted.Spec.Taints = []corev1.Taint{{Key: "dedicated",
		Value: "batch", Effect: corev1.TaintEffectNoSchedule}}
	c.update(tainted)
	kept := ds.DeepCopy()
	setAgentCounts(kept, 1, 1)
	kept.Status.NumberMisscheduled = 1
	c.update(kept)
	c.after(30 * time.Minute)
}
