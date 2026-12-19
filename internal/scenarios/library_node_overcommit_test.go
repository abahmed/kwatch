package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/types"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// oomOvercommittedNoPressure: a batch importer with a 30Gi limit and an
// api with a 512Mi limit have run for ten minutes on a 16Gi node. The
// importer grows to 13.7Gi and the kernel kills api at 180Mi in a system
// OOM before the kubelet reports MemoryPressure. The node, whose limits
// add up to far more than its memory, is the cause; api did nothing
// wrong and is not blamed.
func oomOvercommittedNoPressure() scenario {
	return scenario{
		expect: expectation{
			Name: "oom-by-overcommitted-node-without-pressure",
			Description: "The kernel of a node whose pods' limits add up " +
				"to far more than its memory kills a container far " +
				"below its own limit; the kubelet reports no memory " +
				"pressure.",
			Root: "node//n1", Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"deployment/service-a/api"},
			Tail:         duration(5 * time.Minute),
		},
		build: func(c *cluster) { buildOvercommitKill(c, 180) },
	}
}

// oomOwnLimitOnOvercommittedNode: the same node and system OOM, but api
// used 505Mi of its 512Mi: it hit its own limit, and the node's
// overcommit is not why it died.
func oomOwnLimitOnOvercommittedNode() scenario {
	return scenario{
		expect: expectation{
			Name: "oom-at-own-limit-on-overcommitted-node",
			Description: "A container is OOM-killed at its own limit on " +
				"a node whose pods' limits add up to far more than its " +
				"memory and whose kernel reports a system OOM.",
			Root: "deployment/service-a/api", Tier: "notify",
			MaxMessages: 3, MustNotBlame: []string{"node//n1"},
			Tail: duration(5 * time.Minute),
		},
		build: func(c *cluster) { buildOvercommitKill(c, 505) },
	}
}

// buildOvercommitKill runs api (512Mi limit) and an importer (30Gi
// limit) on a 16Gi node for ten minutes, then the kernel reports a
// system OOM and api is killed after using usedMi.
func buildOvercommitKill(c *cluster, usedMi float64) {
	node := c.node("n1", "zone-a")
	c.list(node)
	api := c.deployment("service-a", "api", "registry.internal/api:2.0", 1)
	importer := c.deployment("batch", "importer",
		"registry.internal/importer:1.0", 1)
	c.list(api.objects())
	c.list(importer.objects())
	hog := importer.pod(0, "n1")
	setMemoryLimit(hog, "30Gi")
	running := api.pod(0, "n1")
	setMemoryLimit(running, "512Mi")
	c.list(running, hog)
	c.after(10 * time.Minute)
	victim := api.pod(0, "n1", crashLoop(137, "OOMKilled", "", 1),
		longRun(2*time.Hour))
	mib := float64(1 << 20)
	c.emit(usage(c.now, kube.ContainerID(hog.Namespace, hog.Name, "app"),
		14000*mib),
		inventory.Observation{
			Kind: inventory.Observed, Source: kube.StatsSource, At: c.now,
			Entity: kube.ContainerID(victim.Namespace, victim.Name, "app"),
			Attributes: map[string]inventory.Value{
				kube.AttrMemoryPeak24h: inventory.Number(usedMi * mib),
			},
		})
	event := c.warningEvent(node, "Node", "SystemOOM",
		"System OOM encountered, victim process: api, pid: 4242",
		"kubelet", 1)
	event.InvolvedObject.UID = types.UID(node.Name)
	c.warn(event)
	c.update(victim)
	api.setReady(0)
	c.update(api.objects())
}

// setMemoryLimit sets the memory limit of the pod's first container.
func setMemoryLimit(pod *corev1.Pod, limit string) {
	pod.Spec.Containers[0].Resources.Limits = corev1.ResourceList{
		corev1.ResourceMemory: resource.MustParse(limit),
	}
}
