package scenarios

import (
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// initFetchFromUnpullableBackend: the init container of both replicas
// of a routed, autoscaled Deployment runs a shell loop that downloads
// from the builder Service, whose only pod cannot pull its image. Each
// run retries for five minutes, then exits 1. Its termination message
// is empty: the error line ("Connection refused" to the Service's
// address) is only in its log, which the crash-log round reads a few
// seconds after each exit. The kubelet retries the builder's pull every
// five minutes; when a retry meets an exit, the exit is all that ties
// the caller to the builder at that look. One incident, rooted at the
// builder Deployment, carries every run, the waits and the exits alike.
func initFetchFromUnpullableBackend() scenario {
	return scenario{
		expect: expectation{
			Name: "init-fetch-from-unpullable-backend",
			Description: "The init container of a routed Deployment " +
				"retries a download from a Service whose only pod " +
				"cannot pull its image for five minutes, exits 1 with " +
				"the error only in its log, and restarts, for two " +
				"hours; one incident, rooted at the Service's " +
				"Deployment.",
			Root: "deployment/shop/builder",
			Tier: "page", MaxMessages: 5, MaxPages: 2, Alone: true,
			MustNotBlame: []string{"node//n1", "node//n2",
				"service/shop/builder", "deployment/shop/api"},
			Tail: duration(10 * time.Minute),
		},
		build: buildInitFetchUnpullable,
	}
}

// builderAddress is the cluster address of the builder Service.
const builderAddress = "10.96.0.41"

// fetchLoop is the init container's script: thirty tries, ten seconds
// apart, then a failure.
const fetchLoop = "for i in $(seq 1 30); do\n" +
	"  wget -q -T 20 -O /models/model.bin " +
	"http://%s/api/v1/model/download && exit 0\n" +
	"  echo \"attempt $i failed, retrying in 10s\"; sleep 10\n" +
	"done\n" +
	"echo \"could not fetch model from builder\"; exit 1\n"

// fetchLogTail is the tail of a failed run's log.
var fetchLogTail = []string{
	"wget: can't connect to remote host (" + builderAddress +
		"): Connection refused",
	"attempt 30 failed, retrying in 10s",
	"could not fetch model from builder",
}

func buildInitFetchUnpullable(c *cluster) {
	buildInitFetch(c, func(c *cluster, b *workload) waiter {
		return &pullRetry{c: c, b: b, next: c.now.Add(4 * time.Minute)}
	})
}

// waiter moves the clock on while the builder's pull goes on.
type waiter interface {
	wait(d time.Duration)
}

// buildInitFetch builds the cluster of initFetchFromUnpullableBackend;
// newPulls says how the builder's pull behaves.
func buildInitFetch(
	c *cluster, newPulls func(*cluster, *workload) waiter,
) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "api",
		"registry.example.com/api:6", 2)
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.InitContainers = []corev1.Container{{
			Name: "fetch-model", Image: "busybox:1.36",
			Command: []string{"sh", "-c"},
			Args:    []string{fmt.Sprintf(fetchLoop, c.n("builder"))},
		}}
	})
	w.setReady(0)
	c.list(w.objects())
	b := builderUnpullable(c)
	born := createdAt(c.start.Add(-4 * time.Hour))
	pods := []*corev1.Pod{
		w.pod(0, "n1", born, initRun("", 24, 0)),
		w.pod(1, "n2", born, initRun("", 24, 0))}
	c.list(pods[0], pods[1], clusterService(c, "shop", "api", 8080),
		trafficUnreadySlice(c, "api", pods...),
		trafficIngress(c, "api", ""),
		clusterHPA(c, "shop", "api", "True", "ValidMetricFound", ""))
	pulls := newPulls(c, b)
	pulls.wait(20 * time.Second)
	fetchLogRead(c, pods)
	pulls.wait(4*time.Minute + 40*time.Second)
	for restarts := int32(25); c.now.Before(c.start.Add(2 * time.Hour)); {
		fetchTurn(c, w, pods, pulls, restarts)
		restarts++
	}
}

// fetchTurn is one turn of the init container on both pods from its
// exit: the termination message is empty, the crash-log round reads
// the error line twenty seconds later, the kubelet backs off for five
// minutes, and the next run retries for five minutes before it exits.
func fetchTurn(
	c *cluster, w *workload, pods []*corev1.Pod, pulls waiter,
	restarts int32,
) {
	born := createdAt(c.start.Add(-4 * time.Hour))
	nodes := []string{"n1", "n2"}
	for i, node := range nodes {
		c.update(w.pod(i, node, born, initRun("", restarts, 5*time.Minute)))
	}
	pulls.wait(20 * time.Second)
	fetchLogRead(c, pods)
	pulls.wait(10 * time.Second)
	for i, node := range nodes {
		c.update(w.pod(i, node, born, initCrashLoop("", restarts)))
	}
	pulls.wait(5 * time.Minute)
	for i, node := range nodes {
		c.update(w.pod(i, node, born, initRun("", restarts, 0)))
	}
	pulls.wait(5 * time.Minute)
}

// fetchLogRead is the crash-log round reading the last failed run of
// the init container of each pod.
func fetchLogRead(c *cluster, pods []*corev1.Pod) {
	for _, pod := range pods {
		c.emit(kube.CrashLogObservation(kube.ContainerID(
			pod.Namespace, pod.Name, "fetch-model"), c.now, fetchLogTail))
	}
}

// pullRetry is the kubelet retrying the builder's image every five
// minutes: ErrImagePull for a few seconds, then ImagePullBackOff again.
type pullRetry struct {
	c    *cluster
	b    *workload
	next time.Time
}

// wait moves the clock on by d, retrying the pull when it is due.
func (p *pullRetry) wait(d time.Duration) {
	end := p.c.now.Add(d)
	for !p.next.After(end) {
		p.c.now = p.next
		p.c.update(p.b.pod(0, "n2", waiting("ErrImagePull",
			"rpc error: code = NotFound desc = failed to pull and "+
				"unpack image builder:4: not found")))
		p.c.after(5 * time.Second)
		p.c.update(p.b.pod(0, "n2", waiting("ImagePullBackOff",
			"Back-off pulling image builder:4")))
		p.next = p.next.Add(5 * time.Minute)
	}
	if p.c.now.Before(end) {
		p.c.now = end
	}
}

// builderUnpullable lists the builder Service at its cluster address,
// its only pod unable to pull its image and listed as a not-ready
// endpoint.
func builderUnpullable(c *cluster) *workload {
	b := c.deployment("shop", "builder",
		"registry.example.com/builder:4", 1)
	b.setReady(0)
	c.list(b.objects())
	pod := b.pod(0, "n2", waiting("ImagePullBackOff",
		"Back-off pulling image builder:4"))
	service := clusterService(c, "shop", "builder", 80)
	service.Spec.ClusterIP = builderAddress
	slice := trafficSlice(c, "builder", pod)
	slice.Endpoints[0].Conditions.Ready = boolPtr(false)
	c.list(pod, service, slice)
	return b
}
