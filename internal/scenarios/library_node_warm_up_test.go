package scenarios

import (
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// warmUpScenarios are pods moved to a node that replaced an older one of
// the same name: their sandboxes fail while the new node's network agent
// starts.
func warmUpScenarios() []scenario {
	return []scenario{nodeAgentWarmUpThenOwnFailures(),
		nodeAgentWarmUpNeverEnds(), nodeStuckThenOwnFailures()}
}

// warmUpEnd is how the network agent of the new node ends.
type warmUpEnd int

const (
	// warmUpBrief: the agent comes up within two minutes.
	warmUpBrief warmUpEnd = iota
	// warmUpNever: the agent never comes up.
	warmUpNever
	// warmUpLate: the agent comes up after twenty minutes.
	warmUpLate
)

// warmUpApps are the workloads whose pods move to the new node.
var warmUpApps = []string{"app-a", "app-b", "app-c"}

// warmUpSandboxMessage is what the kubelet quotes while the network
// agent of a node that has just joined does not answer yet. Each try
// makes a new sandbox, so each names another one: try is the seconds
// since the node joined.
func warmUpSandboxMessage(try int) string {
	return fmt.Sprintf("Failed to create pod sandbox: rpc error: code = "+
		"Unknown desc = failed to setup network for sandbox \"7d%04d\": "+
		"plugin type=\"bridge\" failed (add): dial tcp 127.0.0.1:50051: "+
		"connect: connection refused", try)
}

// warmUpExecFormat is the crash of an image not built for the node's CPU.
const warmUpExecFormat = "exec /usr/bin/sh: exec format error"

// The builds app-a's tag names. Its pod on the old arm64 n3 runs a build
// for both CPUs; the tag was pushed again since with a build for amd64
// alone, which every later pod of app-a pulls.
const (
	warmUpBothCPUs = "registry.example.com/app-a@sha256:" +
		"aaaa1111bbbb2222cccc3333dddd4444eeee5555ffff66667777888899990000"
	warmUpAmd64Only = "registry.example.com/app-a@sha256:" +
		"5555ffff66667777888899990000aaaa1111bbbb2222cccc3333dddd4444eeee"
)

// warmUpDatabaseLines are what app-b and app-c log while their database
// refuses connections.
var warmUpDatabaseLines = []string{"info: starting",
	"error: failed to connect to 10.0.2.15:5432",
	"---> socket error (111): Connection refused"}

// warmUpMetricsFailure is the autoscaler of app-a reading no metrics.
const warmUpMetricsFailure = "failed to get memory utilization: unable " +
	"to get metrics for resource memory: no metrics returned from " +
	"resource metrics API"

// nodeAgentWarmUpThenOwnFailures: node n3 is replaced by a new node of
// the same name. The pods of three workloads move to it and cannot set
// up their sandbox for two minutes while its network agent starts. Then
// they start and keep failing for their own reasons for hours: app-a's
// image is not built for the node's CPU (its tag now names a build for
// amd64 alone, warmUpAmd64Only), app-b and app-c cannot reach
// their database, and app-a's autoscaler reads no metrics. The node is
// Ready throughout and is never the cause. app-b and app-c are told as
// incidents of their own, as in node-stuck-then-own-failures.
func nodeAgentWarmUpThenOwnFailures() scenario {
	return scenario{
		expect: expectation{
			Name: "node-agent-warm-up-then-own-failures",
			Description: "Pods of three workloads fail sandbox setup " +
				"for two minutes on a new node, then fail for hours " +
				"for their own reasons: an exec format error and a " +
				"database that refuses connections.",
			Root: "deployment/shop/app-a",
			OtherRoots: []string{"deployment/shop/app-b",
				"deployment/shop/app-c"},
			Tier:        "notify",
			MaxMessages: 12, MaxPages: 2,
			MustNotBlame: []string{"node//n3", "node//n1", "node//n2"},
			Tail:         duration(30 * time.Minute),
		},
		build: func(c *cluster) { buildWarmUp(c, warmUpBrief) },
	}
}

// nodeAgentWarmUpNeverEnds: the same replacement, but the new node's
// network never comes up: the pods of the three workloads keep failing
// sandbox setup for twenty minutes, past any warm-up. The node is the
// cause.
func nodeAgentWarmUpNeverEnds() scenario {
	return scenario{
		expect: expectation{
			Name: "node-agent-warm-up-never-ends",
			Description: "Pods of three workloads on a new node keep " +
				"failing sandbox setup for twenty minutes while other " +
				"nodes are fine.",
			Root: "node//n3", Tier: "notify", MaxMessages: 3,
			BootHeld: true, MustNotBlame: []string{"node//n1", "node//n2"},
			Tail: duration(5 * time.Minute),
		},
		build: func(c *cluster) { buildWarmUp(c, warmUpNever) },
	}
}

// warmUpWork is one workload of the scenario and its Service.
type warmUpWork struct {
	name string
	w    *workload
}

// buildWarmUp lists two old amd64 nodes and the old arm64 node n3 with
// the workloads' pods. n3 is cordoned and removed; a new n3 joins and
// the pods move there; end says when their sandboxes come up.
func buildWarmUp(c *cluster, end warmUpEnd) {
	agent := warmUpAgent(c)
	c.list(agent)
	for _, name := range []string{"n1", "n2"} {
		c.list(warmUpNode(c, name, "amd64"), agentPod(c, agent, name))
	}
	old := warmUpNode(c, "n3", "arm64")
	c.list(old, agentPod(c, agent, "n3"))
	works := warmUpWorks(c)
	c.after(10 * time.Minute)
	cordoned := last(c, old)
	cordoned.Spec.Unschedulable = true
	c.update(cordoned)
	c.after(90 * time.Second)
	c.remove(last(c, agentPod(c, agent, "n3")))
	for _, work := range works {
		c.remove(last(c, work.w.pod(0, "n3")))
		work.w.setReady(0)
		c.update(work.w.objects())
	}
	c.remove(last(c, old))
	c.after(30 * time.Second)
	born := c.now
	fresh := warmUpNode(c, "n3", "arm64")
	fresh.UID = types.UID("n3-replacement")
	fresh.CreationTimestamp = metav1.NewTime(born)
	c.create(fresh)
	c.create(agentPod(c, agent, "n3", createdAt(born), creating))
	warmUpCreate(c, works, born)
	warmUpSandboxFails(c, works, born, 4, 25*time.Second)
	c.update(agentPod(c, agent, "n3", startedNow, createdAt(born)))
	if end != warmUpBrief {
		warmUpSandboxFails(c, works, born, 10, 2*time.Minute)
	}
	if end == warmUpNever {
		return
	}
	if end == warmUpLate {
		c.update(agentPod(c, agent, "n3", startedNow, createdAt(born)))
	}
	c.after(20 * time.Second)
	warmUpOwnFailures(c, works, born, c.now)
}

// warmUpAgent is the network agent DaemonSet of every node.
func warmUpAgent(c *cluster) *appsv1.DaemonSet {
	labels := map[string]string{"app": c.n("net-agent")}
	ds := &appsv1.DaemonSet{
		ObjectMeta: c.meta("kube-system", "net-agent"),
		Spec: appsv1.DaemonSetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: podTemplate(labels,
				"registry.example.com/net-agent:1"),
		},
	}
	ds.Generation, ds.Status.ObservedGeneration = 1, 1
	setAgentCounts(ds, 3, 3)
	return ds
}

// warmUpNode is a node of the workers pool with the CPU architecture.
func warmUpNode(c *cluster, name, arch string) *corev1.Node {
	node := workerNode(c, name)
	node.Labels["kubernetes.io/arch"] = arch
	return node
}

// warmUpWorks lists the three workloads, each with one ready pod on n3,
// a Service and an autoscaler for app-a.
func warmUpWorks(c *cluster) []warmUpWork {
	var out []warmUpWork
	probe := &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
			Path: "/ready", Port: intstr.FromInt(8080)}},
		PeriodSeconds: 10, FailureThreshold: 3,
	}
	for _, name := range warmUpApps {
		w := c.deployment("shop", name, "registry.example.com/"+name+":2", 1)
		configTemplate(w, func(spec *corev1.PodSpec) {
			spec.Containers[0].ReadinessProbe = probe
		})
		c.list(w.objects())
		var build []podState
		if name == warmUpApps[0] {
			build = append(build, runsDigest(warmUpBothCPUs))
		}
		pod := w.pod(0, "n3", build...)
		c.list(pod, clusterService(c, "shop", name, 8080),
			trafficSlice(c, name, pod))
		out = append(out, warmUpWork{name: name, w: w})
	}
	c.list(clusterHPA(c, "shop", "app-a", "True", "ValidMetricFound", ""))
	return out
}

// warmUpPod is the replacement pod of work on the new n3.
func warmUpPod(
	work warmUpWork, born time.Time, states ...podState,
) *corev1.Pod {
	return work.w.pod(1, "n3", append(states, createdAt(born))...)
}

// warmUpCreate creates the replacement pods, still creating.
func warmUpCreate(c *cluster, works []warmUpWork, born time.Time) {
	c.after(10 * time.Second)
	for _, work := range works {
		pod := warmUpPod(work, born, creating)
		c.create(pod)
		c.update(trafficUnreadySlice(c, work.name, pod))
	}
}

// warmUpSandboxFails repeats the sandbox failure of every replacement
// pod, times times, one gap apart.
func warmUpSandboxFails(
	c *cluster, works []warmUpWork, born time.Time, times int,
	gap time.Duration,
) {
	for round := range times {
		c.after(gap)
		for _, work := range works {
			pod := warmUpPod(work, born, creating)
			gapKubelet(c, pod, "FailedCreatePodSandBox",
				warmUpSandboxMessage(int(c.now.Sub(born).Seconds())),
				int32(round+1))
		}
	}
}

// warmUpOwnFailures starts the replacement pods: app-a, which pulls the
// build for amd64 alone, crashes with an exec format error, app-b and
// app-c run without passing readiness because their database refuses
// connections, and app-a's autoscaler reads no metrics. The containers
// start at up. After three hours
// app-a's pod moves to an amd64 node and runs; after four the database
// is back.
func warmUpOwnFailures(
	c *cluster, works []warmUpWork, born, up time.Time,
) {
	restarts := int32(0)
	for step := 0; step < 48; step++ {
		restarts++
		if step < 36 {
			c.update(warmUpPod(works[0], born,
				crashLoop(255, "Error", warmUpExecFormat, restarts),
				runsDigest(warmUpAmd64Only)))
		}
		if step == 36 {
			warmUpMoveApp(c, works[0], born)
		}
		for _, work := range works[1:] {
			warmUpUnready(c, work, born, up, restarts)
		}
		warmUpMetrics(c, restarts)
		c.after(5 * time.Minute)
	}
	for _, work := range works[1:] {
		pod := warmUpPod(work, born, ranSince(up))
		c.update(pod, trafficSlice(c, work.name, pod))
		work.w.setReady(1)
		c.update(work.w.objects())
	}
	for range 6 {
		warmUpMetrics(c, restarts)
		c.after(5 * time.Minute)
	}
}

// warmUpMoveApp replaces app-a's crashing pod by one on n1 that runs.
func warmUpMoveApp(c *cluster, work warmUpWork, born time.Time) {
	c.remove(last(c, warmUpPod(work, born)))
	pod := work.w.pod(2, "n1", startedNow, runsDigest(warmUpAmd64Only))
	c.create(pod)
	c.update(trafficSlice(c, work.name, pod))
	work.w.setReady(1)
	c.update(work.w.objects())
}

// warmUpUnready is a pod that runs and fails its readiness probe, and
// the log line that says why.
func warmUpUnready(
	c *cluster, work warmUpWork, born, up time.Time, count int32,
) {
	pod := warmUpPod(work, born, ranSince(up), notReadySince(up))
	c.update(pod)
	ev := c.warningEvent(pod, "Pod", "Unhealthy", "Readiness probe "+
		"failed: HTTP probe failed with statuscode: 503", "kubelet",
		count*3)
	ev.InvolvedObject.UID = pod.UID
	ev.InvolvedObject.FieldPath = "spec.containers{app}"
	c.warn(ev)
	c.emit(kube.ProbeLogObservation(containerOf(pod), c.now,
		warmUpDatabaseLines))
}

// warmUpMetrics is app-a's autoscaler failing to read memory metrics.
func warmUpMetrics(c *cluster, count int32) {
	hpa := clusterHPA(c, "shop", "app-a", "False",
		"FailedGetResourceMetric", warmUpMetricsFailure)
	c.update(hpa)
	c.warn(c.warningEvent(hpa, "HorizontalPodAutoscaler",
		"FailedGetResourceMetric", warmUpMetricsFailure,
		"horizontal-pod-autoscaler", count))
}
