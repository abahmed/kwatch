package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const archMovedMessage = "exec /app/warehouse: exec format error"

// execFormatThroughScaleDown: the only replica of warehouse has crashed
// with "exec format error" on arm64 node n1 for most of an hour. The
// autoscaler then removes n1; the pod moves to arm64 node n2 and crashes
// there the same way. The removal explains nothing: the crash was there
// long before it, on another node, and it stays warehouse's own.
func execFormatThroughScaleDown() scenario {
	return scenario{
		expect: expectation{
			Name: "exec-format-error-through-scale-down",
			Description: "The only replica of a Deployment crashes with " +
				"\"exec format error\" on an arm64 node for most of an " +
				"hour; the autoscaler removes that node and the moved " +
				"pod crashes the same way on another arm64 node.",
			Root: "deployment/shop/warehouse", Tier: "notify",
			MaxMessages: 1, Alone: true,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(40 * time.Minute),
		},
		build: buildArchScaleDown,
	}
}

func buildArchScaleDown(c *cluster) {
	n1, n2 := c.node("n1", "zone-a"), c.node("n2", "zone-a")
	for _, node := range []*corev1.Node{n1, n2} {
		node.Labels["kubernetes.io/arch"] = "arm64"
		c.list(node)
	}
	w := c.deployment("shop", "warehouse",
		"registry.example.com/warehouse:2.0.0-beta.4", 1)
	w.setReady(0)
	c.list(w.objects())
	restarts := int32(4)
	c.list(w.pod(0, "n1", crashLoop(255, "Error", archMovedMessage,
		restarts)))
	for ; restarts < 14; restarts++ {
		c.after(5 * time.Minute)
		c.update(w.pod(0, "n1", crashLoop(255, "Error", archMovedMessage,
			restarts)))
	}
	scaleDownNode(c, last(c, n1))
	c.after(90 * time.Second)
	born := c.now
	c.remove(w.pod(0, "n1"))
	c.remove(last(c, n1))
	for restarts := int32(1); restarts <= 8; restarts++ {
		c.after(time.Minute)
		pod := w.pod(1, "n2", crashLoop(255, "Error", archMovedMessage,
			restarts))
		pod.CreationTimestamp = metav1.NewTime(born)
		c.update(pod)
	}
}

// scaleDownNode cordons node with the autoscaler's removal taint and
// records the cloud's notice that its instance is terminating.
func scaleDownNode(c *cluster, node *corev1.Node) {
	node.Spec.Unschedulable = true
	node.Spec.Taints = []corev1.Taint{{
		Key: "ToBeDeletedByClusterAutoscaler", Effect: "NoSchedule",
	}}
	c.update(node)
	c.after(time.Minute)
	ev := c.warningEvent(node, "Node", "InstanceTerminating",
		"Instance is terminating", "node-termination-handler", 1)
	ev.Type = corev1.EventTypeNormal
	c.warn(ev)
}

// amd64NodeScaledDown: api-service runs two replicas on n1, the only
// amd64 node, and its image is built for amd64 only. The autoscaler
// removes n1; the replacements land on arm64 nodes n2 and n3 and crash
// with "exec format error". The removal took away the only nodes the
// image runs on, so n1 is the cause, not the Deployment or the arm64
// nodes the pods now sit on.
func amd64NodeScaledDown() scenario {
	return scenario{
		expect: expectation{
			Name: "amd64-node-scaled-down-pods-land-on-arm64",
			Description: "The only amd64 node is scaled down; pods of " +
				"an amd64-only image land on arm64 nodes and crash " +
				"with \"exec format error\".",
			Root: "node//n1", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n2", "node//n3",
				"deployment/shop/api-service"},
			Tail: duration(20 * time.Minute),
		},
		build: buildAmd64ScaledDown,
	}
}

func buildAmd64ScaledDown(c *cluster) {
	n1 := c.node("n1", "zone-a")
	n1.Labels["kubernetes.io/arch"] = "amd64"
	c.list(n1)
	for _, name := range []string{"n2", "n3"} {
		node := c.node(name, "zone-a")
		node.Labels["kubernetes.io/arch"] = "arm64"
		c.list(node)
	}
	w := c.deployment("shop", "api-service",
		"registry.example.com/api-service:3.2.0", 2)
	c.list(w.objects())
	c.list(w.pod(0, "n1"), w.pod(1, "n1"))
	c.after(time.Hour)
	scaleDownNode(c, last(c, n1))
	c.after(90 * time.Second)
	born := c.now
	w.setReady(0)
	c.update(w.objects())
	c.remove(w.pod(0, "n1"), w.pod(1, "n1"))
	c.remove(last(c, n1))
	for restarts := int32(1); restarts <= 6; restarts++ {
		c.after(time.Minute)
		for i, node := range []string{"n2", "n3"} {
			pod := w.pod(i+2, node, crashLoop(255, "Error",
				"exec /app/api-service: exec format error", restarts))
			pod.CreationTimestamp = metav1.NewTime(born)
			c.update(pod)
		}
	}
}
