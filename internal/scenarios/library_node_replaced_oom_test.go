package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// nodeReplacedScenarios are failures on a node that replaced an earlier
// machine of the same name.
func nodeReplacedScenarios() []scenario {
	return []scenario{oomHoursAfterNodeReplaced()}
}

// oomHoursAfterNodeReplaced: node-a is tainted, then replaced by a new
// machine of the same name. The API's pod starts on the new machine; its
// readiness probe fails now and then for hours, never long enough to
// take it out of service. Eleven hours later the container is
// OOM-killed once and runs again. Neither the earlier machine's taint
// nor the replacement comes before this failure.
func oomHoursAfterNodeReplaced() scenario {
	return scenario{
		expect: expectation{
			Name: "oom-hours-after-node-replaced",
			Description: "A node is tainted and replaced by a new " +
				"machine of the same name; eleven hours later a " +
				"container on it is OOM-killed once.",
			Root: "deployment/shop/api", Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"node//node-a"},
			Tail:         duration(30 * time.Minute),
		},
		build: buildOOMAfterReplacement,
	}
}

// replacedRun is how long the API runs on the new machine before it is
// OOM-killed.
const replacedRun = 11 * time.Hour

func buildOOMAfterReplacement(c *cluster) {
	old := c.node("node-a", "zone-a")
	c.list(old)
	c.after(5 * time.Minute)
	tainted := last(c, old)
	tainted.Spec.Taints = []corev1.Taint{{Key: "maintenance",
		Effect: corev1.TaintEffectNoSchedule}}
	c.update(tainted)
	c.after(5 * time.Minute)
	c.remove(last(c, old))
	c.after(5 * time.Minute)
	born := c.now
	fresh := c.node("node-a", "zone-a")
	fresh.UID = types.UID("node-a-replacement")
	fresh.CreationTimestamp = metav1.NewTime(born)
	c.create(fresh)
	c.after(2 * time.Minute)
	w := c.deployment("shop", "api", "registry.example.com/api:2.0", 1)
	withMemoryLimit(w, "512Mi")
	started := born.Add(time.Minute)
	pod := w.pod(0, "node-a", ranSince(started))
	c.list(w.objects())
	c.list(pod)
	readinessSeries(c, pod, born, replacedRun-3*time.Minute)
	killed := c.now.Add(-10 * time.Second)
	c.update(w.pod(0, "node-a", ranSince(started),
		crashOutOfMemory(1), ranFor(killed.Sub(started))))
	c.after(20 * time.Second)
	c.update(w.pod(0, "node-a", ranSince(started),
		oomRestarted(1, started, killed)))
}

// readinessSeries is the kubelet's one Unhealthy event about the pod's
// readiness probe, counting up every half hour from first for d.
func readinessSeries(
	c *cluster, pod *corev1.Pod, first time.Time, d time.Duration,
) {
	end := c.now.Add(d)
	for n := int32(1); c.now.Before(end); n++ {
		ev := appProbeEvent(c, pod, "Readiness", n)
		ev.FirstTimestamp = metav1.NewTime(first)
		c.warn(ev)
		c.after(min(30*time.Minute, end.Sub(c.now)))
	}
}

// withMemoryLimit sets the app container's memory request and limit in
// the workload's pod template, before any pod is built.
func withMemoryLimit(w *workload, limit string) {
	set := lifecycleMemoryLimit(limit)
	set(&w.deployment.Spec.Template.Spec)
	set(&w.replicaSet.Spec.Template.Spec)
}

// oomRestarted is a running, ready container, started now, whose run
// from started to killed ended in an OOM kill.
func oomRestarted(restarts int32, started, killed time.Time) podState {
	return func(c *cluster, pod *corev1.Pod) {
		status := &pod.Status.ContainerStatuses[0]
		status.RestartCount = restarts
		status.State = corev1.ContainerState{
			Running: &corev1.ContainerStateRunning{
				StartedAt: metav1.NewTime(c.now)},
		}
		status.LastTerminationState = corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 137, Reason: "OOMKilled",
				StartedAt:  metav1.NewTime(started),
				FinishedAt: metav1.NewTime(killed),
			},
		}
	}
}
