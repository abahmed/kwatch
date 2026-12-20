package scenarios

import (
	"time"

	"k8s.io/apimachinery/pkg/types"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// nodeSignalScenarios are node causes read from the node's own events:
// what node-problem-detector logs without setting a condition, and the
// kernel's system OOM when no container's OOM kill accounts for it. Each
// has a look-alike that must not be blamed on the node.
func nodeSignalScenarios() []scenario {
	return []scenario{
		nodeProblemEventsOnly(), nodeSystemOOMUnlabelled(),
		nodeSystemOOMKubelet(), nodeClockEventAppCrash(),
		nodeClockEventQuiet(), nodeOwnLimitOOMOldSystemOOM(),
	}
}

// nodeNote delivers a Warning event written by source about node name.
func nodeNote(
	c *cluster, name, reason, message, source string, count int32,
) {
	node := last(c, c.node(name, "zone-a"))
	event := c.warningEvent(node, "Node", reason, message, source, count)
	event.InvolvedObject.UID = types.UID(node.Name)
	c.warn(event)
}

// nodeProblemEventsOnly: the node problem detector logs a hung task and
// a hung container runtime on n2 without setting any condition; pods
// there time out their probes, their replicas elsewhere work.
func nodeProblemEventsOnly() scenario {
	return scenario{
		expect: g2Exp("node-problem-events-only",
			"A node problem detector logs TaskHung and DockerHung on a "+
				"node that is Ready and sets no condition; the pods on "+
				"it time out their probes, their replicas on other "+
				"nodes work.",
			"node//n2", "notify", "deployment/shop/orders",
			"deployment/shop/service-b", "deployment/shop/cart").
			tail(10 * time.Minute),
		build: func(c *cluster) {
			pool := gap3Fleet(c)
			c.after(2 * time.Minute)
			nodeNote(c, "n2", "TaskHung", "task docker:7421 blocked "+
				"for more than 120 seconds.", "kernel-monitor", 3)
			nodeNote(c, "n2", "DockerHung", "docker daemon hung for "+
				"more than 120 seconds", "docker-monitor", 3)
			gap3Stall(c, pool, "n2", 1, "Readiness probe failed: Get "+
				"\"http://10.244.2.9:8080/ready\": context deadline "+
				"exceeded (Client.Timeout exceeded while awaiting "+
				"headers)", 6)
		},
	}
}

// nodeSystemOOMUnlabelled: the kernel kills a process of n2 for memory
// and the pods on it die with exit 137 and no OOMKilled reason, so no
// container's own OOM kill explains them. The node's SystemOOM does.
func nodeSystemOOMUnlabelled() scenario {
	return scenario{
		expect: g2Exp("node-system-oom-unlabelled-kills",
			"The kernel of a node reports a system OOM and the pods on "+
				"it exit with 137 without an OOMKilled reason; their "+
				"replicas on other nodes work.",
			"node//n2", "notify", "deployment/shop/orders",
			"deployment/shop/service-b", "deployment/shop/cart").
			tail(10 * time.Minute),
		build: func(c *cluster) {
			pool := gap3Fleet(c)
			c.after(2 * time.Minute)
			nodeNote(c, "n2", "SystemOOM", "System OOM encountered, "+
				"victim process: java, pid: 4242", "kubelet", 1)
			for round := int32(1); round <= 4; round++ {
				for _, w := range pool {
					c.update(w.pod(1, "n2", crashLoop(137, "Error", "",
						round)))
					w.setReady(2)
					c.update(w.objects())
				}
				c.after(time.Minute)
			}
		},
	}
}

// nodeSystemOOMKubelet: the kernel kills the kubelet of n2 for memory;
// the node stops reporting. The system OOM is named before the outage.
func nodeSystemOOMKubelet() scenario {
	return scenario{
		expect: g2Exp("node-system-oom-kills-kubelet",
			"The kernel of a node kills its kubelet in a system OOM and "+
				"the node stops reporting; its pods go unready.",
			"node//n2", "page", "deployment/shop/orders",
			"deployment/shop/service-b", "deployment/shop/cart").
			budget(3).tail(10 * time.Minute),
		build: func(c *cluster) {
			pool := gap3Fleet(c)
			c.after(2 * time.Minute)
			nodeNote(c, "n2", "SystemOOM", "System OOM encountered, "+
				"victim process: kubelet, pid: 912", "kernel-monitor", 1)
			c.after(time.Minute)
			nodeLose(c, last(c, c.node("n2", "zone-a")))
			c.after(40 * time.Second)
			for _, w := range pool {
				c.update(w.pod(1, "n2", notReady))
			}
			c.after(5 * time.Minute)
		},
	}
}

// nodeClockEventAppCrash: a clock-sync warning from the node problem
// detector on n2 while one app crashes on its own error. A clock event
// is not why a program panics.
func nodeClockEventAppCrash() scenario {
	return scenario{
		expect: g2Exp("node-clock-event-app-crash",
			"A node problem detector logs an NTP warning on a node "+
				"while an app there crashes on its own error; the node "+
				"is not blamed.",
			"deployment/shop/orders", "notify", "node//n2").
			tail(10 * time.Minute),
		build: func(c *cluster) {
			pool := gap3Fleet(c)
			c.after(2 * time.Minute)
			nodeNote(c, "n2", "NTPIsDown", "ntp service is not running",
				"ntp-custom-plugin-monitor", 3)
			c.after(time.Minute)
			for round := int32(1); round <= 4; round++ {
				c.update(pool[0].pod(1, "n2", crashLoop(2, "Error",
					"panic: invoice total mismatch", round)))
				pool[0].setReady(1)
				c.update(pool[0].objects())
				c.after(time.Minute)
			}
		},
	}
}

// nodeClockEventQuiet: the same NTP warning and nothing fails.
func nodeClockEventQuiet() scenario {
	return scenario{
		expect: g2Quiet("node-clock-event-quiet",
			"A node problem detector logs an NTP warning on a healthy "+
				"node and nothing fails; nothing is said.").
			tail(20 * time.Minute),
		build: func(c *cluster) {
			gap3Fleet(c)
			c.after(2 * time.Minute)
			nodeNote(c, "n2", "NTPIsDown", "ntp service is not running",
				"ntp-custom-plugin-monitor", 3)
			c.after(10 * time.Minute)
		},
	}
}

// nodeOwnLimitOOMOldSystemOOM: a container is killed at its own limit on
// a node whose last system OOM was 20 minutes earlier. The old event is
// not why.
func nodeOwnLimitOOMOldSystemOOM() scenario {
	return scenario{
		expect: expectation{
			Name: "node-own-limit-oom-after-old-system-oom",
			Description: "A container is OOM-killed at its own limit on " +
				"a node that logged a system OOM 20 minutes earlier; the " +
				"kill stays the container's.",
			Root: "deployment/shop/api", Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			nodeNote(c, "n1", "SystemOOM", "System OOM encountered, "+
				"victim process: importer, pid: 4242", "kubelet", 1)
			c.after(20 * time.Minute)
			api := c.deployment("shop", "api",
				"registry.example.com/api:2.0", 1)
			api.setReady(0)
			c.list(api.objects())
			victim := api.pod(0, "n1", crashLoop(137, "OOMKilled", "", 4),
				longRun(2*time.Hour))
			c.list(victim)
			c.emit(inventory.Observation{
				Kind: inventory.Observed, Source: kube.StatsSource,
				At: c.now, Entity: kube.ContainerID(victim.Namespace,
					victim.Name, "app"),
				Attributes: map[string]inventory.Value{
					kube.AttrMemoryPeak24h: inventory.Number(
						505 * float64(1<<20)),
				},
			})
			c.after(time.Minute)
		},
	}
}
