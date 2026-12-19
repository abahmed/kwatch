package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// podSlotBurstFinishes: a batch Job starts 24 pods at once and fills
// every node to its pod limit; replicas two Deployments add wait a few
// minutes with "Too many pods", then the Job completes and they are
// placed. Nothing lasts long enough to report.
func podSlotBurstFinishes() scenario {
	return scenario{
		expect: expectation{
			Name: "pod-slot-burst-finishes",
			Description: "A Job's burst of pods fills every node's pod " +
				"limit for a few minutes; two waiting replicas are " +
				"placed once it completes.",
			Quiet: true,
			Tail:  duration(10 * time.Minute),
		},
		build: buildPodSlotBurst,
	}
}

func buildPodSlotBurst(c *cluster) {
	names := []string{"n1", "n2", "n3"}
	for _, name := range names {
		node := c.node(name, "zone-a")
		node.Status.Allocatable[corev1.ResourcePods] =
			resource.MustParse("10")
		c.list(node)
	}
	victims := gap2Spread(c, []string{"shop/service-a",
		"service-c/invoices"}, names[:1])
	c.after(10 * time.Minute)
	job := retryJob(c, "burst", 2)
	parallel := int32(24)
	job.Spec.Parallelism = &parallel
	c.create(job)
	for i := range 24 {
		pod := retryPod(c, job, i, "")
		pod.Spec.NodeName = c.n(names[i%3])
		c.create(pod)
	}
	c.after(time.Minute)
	message := "0/3 nodes are available: 3 Too many pods. " +
		"preemption: 0/3 nodes are available: 3 No preemption " +
		"victims found for incoming pod."
	for _, w := range victims {
		*w.deployment.Spec.Replicas = 2
		w.setReady(1)
		c.update(w.objects())
		c.create(w.pod(1, "", pendingUnscheduled(message)))
	}
	for m := int32(1); m <= 2; m++ {
		c.after(time.Minute)
		for _, w := range victims {
			g2Event(c, last(c, w.pod(1, "")), "Pod",
				"FailedScheduling", message, "default-scheduler", m)
		}
	}
	c.after(5 * time.Second)
	for i := range 24 {
		pod := retryPod(c, job, i, "")
		pod.Spec.NodeName = c.n(names[i%3])
		pod.Status.Phase = corev1.PodSucceeded
		c.update(pod)
	}
	finishJob(c, job)
	for _, w := range victims {
		c.update(w.pod(1, "n2"))
		w.setReady(2)
		c.update(w.objects())
	}
}
