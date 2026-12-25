package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ownServiceScenarios are seen on a real cluster: the Service of a
// crashing pod has a backend for the moment of each run. It neither
// recovers nor spreads the failure; the workload that waits for it does.
func ownServiceScenarios() []scenario {
	return []scenario{{
		expect: g2Exp("own-service-blinks-while-its-pod-crashes",
			"The new cache crashes at start and its Service has a backend "+
				"for a second of each run; web never passes readiness "+
				"without it.",
			"deployment/shop/cache", "notify", "deployment/shop/web",
			"node//n1").tail(5 * time.Minute),
		build: buildOwnServiceBlinks,
	}}
}

func buildOwnServiceBlinks(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	c.list(&corev1.Namespace{ObjectMeta: c.meta("", "shop")})
	cache := c.deployment("shop", "cache", "registry.example.com/cache:1", 1)
	web := c.deployment("shop", "web", "registry.example.com/web:1", 1)
	configTemplate(web, func(spec *corev1.PodSpec) {
		spec.Containers[0].Command = []string{"sh", "-c", "until nc -z " +
			c.n("cache") + " 6379; do echo \"waiting for " +
			c.n("cache") + ":6379\"; sleep 3; done; exec web"}
	})
	cache.setReady(0)
	web.setReady(0)
	service := clusterService(c, "shop", "cache", 6379)
	c.after(time.Second)
	c.create(service)
	for _, w := range []*workload{cache, web} {
		c.create(w.objects())
	}
	c.create(cache.pod(0, "n1", startedNow), web.pod(0, "n1", startedNow,
		notReady))
	line := "fatal: cannot open dump.rdb: wrong signature"
	probe, failed := web.pod(0, "n1", startedNow, notReady), int32(0)
	logged := inventory.CoreID(kube.KindContainer, probe.Namespace,
		probe.Name+"/app")
	c.after(10 * time.Second)
	c.emit(inventory.Observation{Kind: inventory.Observed,
		Source: "probe-log", Entity: logged, At: c.now,
		Attributes: map[string]inventory.Value{
			kube.AttrProbeLogLine: inventory.Text("error: could not " +
				"connect to " + c.n("cache") +
				":6379: connection refused")}})
	for i, wait := range []time.Duration{0, 10, 20, 40, 80, 160} {
		for end := c.now.Add(wait * time.Second); c.now.Before(end); {
			c.after(10 * time.Second)
			failed++
			ev := c.warningEvent(probe, "Pod", "Unhealthy",
				"Readiness probe failed: dial tcp 10.244.0.9:8080: "+
					"connect: connection refused", "kubelet", failed)
			ev.InvolvedObject.FieldPath = "spec.containers{app}"
			c.warn(ev)
		}
		if i > 0 {
			c.update(cache.pod(0, "n1",
				ranOnce(int32(i), c.now.Add(-wait*time.Second))))
			c.update(clusterSlice(c, "shop", "cache",
				cache.pod(0, "n1")))
		}
		c.after(time.Second)
		c.update(cache.pod(0, "n1",
			crashLoop(1, "Error", line, int32(i)),
			ranOnce(int32(i), c.now)))
		c.update(withoutReady(clusterSlice(c, "shop", "cache",
			cache.pod(0, "n1"))))
	}
}

// ranOnce is a container whose last run lasted less than a second.
func ranOnce(restarts int32, ended time.Time) podState {
	return func(c *cluster, pod *corev1.Pod) {
		status := &pod.Status.ContainerStatuses[0]
		status.RestartCount = restarts
		if status.State.Running != nil {
			status.State.Running.StartedAt = metav1.NewTime(c.now)
		}
		message := ""
		if last := status.LastTerminationState.Terminated; last != nil {
			message = last.Message
		}
		status.LastTerminationState = corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 1, Reason: "Error", Message: message,
				StartedAt:  metav1.NewTime(ended),
				FinishedAt: metav1.NewTime(ended),
			},
		}
	}
}

// withoutReady is slice with its endpoints not ready.
func withoutReady(slice *discoveryv1.EndpointSlice,
) *discoveryv1.EndpointSlice {
	no := false
	for i := range slice.Endpoints {
		slice.Endpoints[i].Conditions.Ready = &no
	}
	return slice
}
