package scenarios

import (
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
)

// releaseFailedScenarios are rollouts that fail without a crashing pod:
// the release is the incident, with one message that says why.
func releaseFailedScenarios() []scenario {
	return []scenario{
		{
			expect: expectation{
				Name: "release-unschedulable-deadline",
				Description: "A Deployment's new revision asks for more " +
					"memory than any node has: its pod stays Pending, " +
					"nothing crashes, and the rollout misses its progress " +
					"deadline.",
				Root: "scheduling//Insufficient memory", Tier: "notify",
				MaxMessages: 3, Tail: duration(20 * time.Minute),
			},
			build: buildReleaseUnschedulable,
		},
		{
			expect: expectation{
				Name: "daemonset-rollout-stalled-old-pods-ready",
				Description: "A DaemonSet's new template never gets a " +
					"ready pod on its first node; the old pods keep " +
					"every other node ready, so no replica is missing.",
				Root: "daemonset/observability/logship", Tier: "notify",
				MaxMessages: 3, Tail: duration(20 * time.Minute),
			},
			build: buildDaemonSetRolloutStalled,
		},
	}
}

func buildReleaseUnschedulable(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "checkout", "registry.example.com/checkout:1", 3)
	c.list(w.objects())
	c.list(w.pod(0, "n1"), w.pod(1, "n2"), w.pod(2, "n1"))
	c.after(5 * time.Minute)
	rs := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/checkout:2"
	})
	rollProgress(w, c, appsv1.DeploymentProgressing, "ReplicaSetUpdated")
	c.update(w.deployment)
	c.create(rs)
	rolled := c.now
	message := "0/2 nodes are available: 2 Insufficient memory. " +
		"preemption: 0/2 nodes are available: 2 No preemption " +
		"victims found for incoming pod."
	c.create(w.pod(3, "", pendingUnscheduled(message)))
	w.deployment.Status.UpdatedReplicas = 1
	w.deployment.Status.UnavailableReplicas = 1
	c.update(w.deployment)
	for m := int32(1); m <= 9; m++ {
		c.after(time.Minute)
		pod := last(c, w.pod(3, ""))
		c.warn(c.warningEvent(pod, "Pod", "FailedScheduling", message,
			"default-scheduler", m))
	}
	c.after(10*time.Minute - c.now.Sub(rolled))
	rollProgress(w, c, appsv1.DeploymentProgressing,
		"ProgressDeadlineExceeded")
	c.update(w.deployment)
	c.after(15 * time.Minute)
}

func buildDaemonSetRolloutStalled(c *cluster) {
	ds := gap3Daemon(c)
	c.after(5 * time.Minute)
	ds.Spec.Template.Spec.Containers[0].Image =
		"registry.example.com/logship:2"
	ds.Generation++
	ds.Status.ObservedGeneration = ds.Generation
	setAgentCounts(ds, 3, 3)
	ds.Status.UpdatedNumberScheduled = 1
	c.update(ds)
	c.update(agentPod(c, ds, "n1", notReady))
	c.after(20 * time.Minute)
}
