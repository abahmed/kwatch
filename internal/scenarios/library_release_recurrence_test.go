package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// oomRecursAfterRelease: a single-replica Deployment runs out of memory
// on its old image, each run killed after about 40 minutes. A new image
// is rolled out and its pod is killed the same way 20 minutes later,
// inside the change window, so the release is a fair first answer. The
// failure then comes back every hour and a half for more than a day. A
// return that begins hours after the release is no failure the change
// rules would blame on it: the later returns must not go on naming the
// release as their cause.
func oomRecursAfterRelease() scenario {
	return scenario{
		expect: expectation{
			Name: "oom-recurs-after-release",
			Description: "A single-replica Deployment is OOMKilled " +
				"before and after a new image is rolled out, and keeps " +
				"being OOMKilled every hour and a half for a day.",
			Root: "deployment/shop/api-service", Tier: "notify",
			MaxMessages:  40,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(75 * time.Minute),
		},
		build: buildOOMRecursAfterRelease,
	}
}

func buildOOMRecursAfterRelease(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "api-service",
		"registry.example.com/api-service:4.2", 1)
	w.rollout(lifecycleMemoryLimit("512Mi"))
	c.list(w.objects())
	c.list(w.pod(0, "n1"))
	c.after(10 * time.Minute)
	lateOOMSpan(c, w, 0, 20*time.Minute)
	recoverFor(c, w, 25*time.Minute)

	old := w.pod(0, "n1")
	rs := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/api-service:4.3"
	})
	c.update(w.deployment)
	c.create(rs)
	c.remove(old)
	recoverFor(c, w, 20*time.Minute)
	restarts := int32(0)
	for range 17 {
		restarts = lateOOMSpan(c, w, restarts, 20*time.Minute)
		recoverFor(c, w, 70*time.Minute)
	}
}

// lateOOMSpan is oomSpan for a container the kernel kills after a run
// of about 40 minutes: no kill comes within seconds of starting.
func lateOOMSpan(
	c *cluster, w *workload, restarts int32, d time.Duration,
) int32 {
	w.setReady(0)
	c.update(w.objects())
	for spent := time.Duration(0); spent < d; spent += 2 * time.Minute {
		restarts++
		c.update(w.pod(0, "n1",
			crashLoop(137, "OOMKilled", "", restarts), ranFor(40*time.Minute)))
		c.after(2 * time.Minute)
	}
	return restarts
}

// ranFor dates the start of the container's last run run before it
// ended.
func ranFor(run time.Duration) podState {
	return func(_ *cluster, pod *corev1.Pod) {
		ended := pod.Status.ContainerStatuses[0].LastTerminationState.
			Terminated
		if ended != nil {
			ended.StartedAt = metav1.NewTime(ended.FinishedAt.Add(-run))
		}
	}
}
