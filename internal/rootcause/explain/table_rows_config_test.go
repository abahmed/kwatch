package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var workloadConfigRowCases = []rowCase{
	{row: "memory-limit-too-low", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			return oomCase(f, 40*time.Second)
		}},
	{row: "ephemeral-limit-too-low", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			return evictedCase(f, "Pod ephemeral local storage usage "+
				"exceeds the total limit of containers 1Mi")
		}},
	{row: "memory-over-request", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			return evictedCase(f, "The node was low on resource: "+
				"memory. Threshold quantity: 100Mi, available: 62Mi. "+
				"Container app was using 7340032Ki, request is 200Mi, "+
				"has larger consumption of memory.")
		}},
	{row: "calls-unserved-port", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			_, failed := callsPort(f, "5050")
			return failed
		}},
	{row: "volume-denied", want: "deployment/shop/db",
		build: func(f *fixture) inventory.EntityID {
			return deniedFile(f, "open /data/lock: permission denied")
		}},
	{row: "own-resolver", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			return ownResolverPod(f, "dnsPolicy Default",
				"java.net.UnknownHostException: db")
		}},
	{row: "probe-port-mismatch", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			pods := f.workload("shop", "api", 2)
			for _, pod := range pods {
				f.observe(containerOf(pod), map[string]inventory.Value{
					kube.AttrContainerPorts: inventory.Text("8080"),
					kube.AttrProbePorts:     inventory.Text("8081"),
				})
				f.fail(containerOf(pod), "Probe.Readiness", degradedH, 2,
					"dial tcp 10.0.0.5:8081: connect: connection refused")
			}
			return containerOf(pods[0])
		}},
	{row: RuleProbeProtocol, want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			pod := f.workload("shop", "api", 1)[0]
			f.fail(containerOf(pod), "Probe.Liveness", degradedH, 2,
				"Liveness probe failed: net/http: HTTP/1.x transport "+
					"connection broken: malformed HTTP response")
			return containerOf(pod)
		}},
	{row: "memory-limit-too-low", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			pod := f.workload("shop", "api", 1)[0]
			f.observe(containerOf(pod), map[string]inventory.Value{
				kube.AttrMemoryLimit: inventory.Number(5 << 20),
				kube.AttrLastMessage: inventory.Text("container init was " +
					"OOM-killed (memory limit too low?): unknown")})
			f.fail(containerOf(pod), "CrashLoop", failingH, 2,
				"StartError")
			return containerOf(pod)
		}},
	// A liveness kill loop is a crash loop to the table, so a probe
	// that checks a port the container does not serve is still found.
	{row: "probe-port-mismatch", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			pods := f.workload("shop", "api", 2)
			for _, pod := range pods {
				f.observe(containerOf(pod), map[string]inventory.Value{
					kube.AttrContainerPorts: inventory.Text("8080"),
					kube.AttrProbePorts:     inventory.Text("8081"),
				})
				f.fail(containerOf(pod), "CrashLoop.Liveness", failingH,
					2, "Liveness probe failed: connection refused")
			}
			return containerOf(pods[0])
		}},
	{row: "startup-budget-too-short", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			pods := f.workload("shop", "api", 3)
			for _, pod := range pods[:2] {
				f.observe(pod, map[string]inventory.Value{
					kube.AttrReady:      inventory.Bool(true),
					kube.AttrStartTime:  inventory.Time(t0.Add(-time.Hour)),
					kube.AttrReadySince: inventory.Time(t0.Add(-58 * time.Minute)),
				})
			}
			f.observe(containerOf(pods[2]), map[string]inventory.Value{
				kube.AttrProbeBudget: inventory.Number(30),
			})
			f.fail(containerOf(pods[2]), "Probe.Startup", failingH, 2, "")
			return containerOf(pods[2])
		}},
	{row: "helper-container-blocks-pod",
		want: "container/shop/api-1-0/proxy",
		build: func(f *fixture) inventory.EntityID {
			pod := f.workload("shop", "api", 1)[0]
			proxy := inventory.CoreID(kube.KindContainer, "shop",
				pod.Name+"/proxy")
			f.observe(proxy, map[string]inventory.Value{
				kube.AttrSidecar: inventory.Bool(true),
			})
			f.relate(proxy, inventory.PartOf, pod)
			f.fail(proxy, "CrashLoop", failingH, 1, "")
			f.fail(pod, "NotReady", degradedH, 2, "")
			return pod
		}},
	{row: "image-drift", want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			pods := f.workload("shop", "api", 2)
			f.fail(inventory.CoreID(kube.KindDeployment, "shop", "api"),
				"ImageDrift", degradedH, 1, "")
			f.fail(containerOf(pods[0]), "CrashLoop", failingH, 2, "")
			return containerOf(pods[0])
		}},
}

// observe sets attributes of id, creating it if needed.
func (f *fixture) observe(
	id inventory.EntityID, attrs map[string]inventory.Value,
) {
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: id,
		Attributes: attrs})
}

// oomCase OOM-kills both replicas of api after runs of the given length.
func oomCase(f *fixture, run time.Duration) inventory.EntityID {
	pods := f.workload("shop", "api", 2)
	for _, pod := range pods {
		f.observe(containerOf(pod), map[string]inventory.Value{
			kube.AttrMemoryLimit:  inventory.Number(64 << 20),
			kube.AttrLastStarted:  inventory.Time(t0.Add(time.Minute)),
			kube.AttrLastFinished: inventory.Time(t0.Add(time.Minute + run)),
		})
		f.fail(containerOf(pod), "OOMKilled", failingH, 2, "")
	}
	return containerOf(pods[0])
}

// TestMemoryLimitNeedsShortRuns: an OOM kill after hours of running is
// a leak, not a limit set too low.
func TestMemoryLimitNeedsShortRuns(t *testing.T) {
	f := newFixture(t)
	effect := oomCase(f, 3*time.Hour)
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Row == "memory-limit-too-low" {
		t.Fatalf("a long run blamed the limit: %+v", c)
	}
}

// TestMemoryLimitNeedsALimit: an OOM kill of a container with no memory
// limit is not a limit set too low.
func TestMemoryLimitNeedsALimit(t *testing.T) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 2)
	for _, pod := range pods {
		f.observe(containerOf(pod), map[string]inventory.Value{
			kube.AttrLastStarted:  inventory.Time(t0.Add(time.Minute)),
			kube.AttrLastFinished: inventory.Time(t0.Add(time.Minute + 40*time.Second)),
		})
		f.fail(containerOf(pod), "OOMKilled", failingH, 2, "")
	}
	if c, ok := f.explain().CauseOf(containerOf(pods[0])); ok &&
		c.Row == "memory-limit-too-low" {
		t.Fatalf("no limit blamed as too low: %+v", c)
	}
}

// TestHelperRowsAreInside: rows that blame the failure's own workload
// say so, and outside rows do not.
func TestHelperRowsAreInside(t *testing.T) {
	for row, want := range map[string]bool{
		"helper-container-blocks-pod": true, "memory-limit-too-low": true,
		"custom-resource-failing": true, "node-not-ready": false,
		"self": false,
	} {
		if InsideRow(row) != want {
			t.Errorf("InsideRow(%s) = %v, want %v", row, !want, want)
		}
	}
}

// evictedCase evicts both replicas of api with the kubelet's message.
func evictedCase(f *fixture, message string) inventory.EntityID {
	pods := f.workload("shop", "api", 2)
	for _, pod := range pods {
		f.fail(pod, "Evicted", failingH, 2, message)
	}
	return pods[0]
}

// An eviction for the node's own disk pressure is not the workload's
// ephemeral-storage limit.
func TestEphemeralLimitNeedsTheLimitMessage(t *testing.T) {
	f := newFixture(t)
	effect := evictedCase(f, "The node was low on resource: "+
		"ephemeral-storage. Threshold quantity: 10%.")
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Row == "ephemeral-limit-too-low" {
		t.Fatalf("node disk pressure blamed the limit: %+v", c)
	}
}

// An eviction for the node's own memory shortage names no container over
// its request, and the node stays the cause.
func TestMemoryOverRequestNeedsTheContainerMessage(t *testing.T) {
	f := newFixture(t)
	effect := evictedCase(f, "The node was low on resource: memory. "+
		"Threshold quantity: 100Mi, available: 62Mi.")
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Row == "memory-over-request" {
		t.Fatalf("node memory pressure blamed the workload: %+v", c)
	}
}
