package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// initMemoryScenarios are init containers ended by their memory limit.
func initMemoryScenarios() []scenario {
	return []scenario{initMemoryKillUnrecorded()}
}

// initMemoryKillUnrecorded: the init container needs more than its 16Mi
// limit and is killed within a second, and the runtime records each kill
// as a bare exit code 137. The pod's own memory peak names the limit in
// the first message.
func initMemoryKillUnrecorded() scenario {
	return scenario{
		expect: expectation{
			Name: "init-memory-kill-unrecorded",
			Description: "An init container is killed at its memory " +
				"limit, recorded only as exit code 137; the pod's " +
				"memory peak reached the limit.",
			Root: "deployment/shop/importer", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"node//n1"},
		},
		build: buildInitMemoryKill,
	}
}

// buildInitMemoryKill is a Deployment whose init container ends with a
// bare 137 on every run, with the pod's peak the kubelet reports.
func buildInitMemoryKill(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "importer",
		"registry.example.com/importer:3", 1)
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.InitContainers = []corev1.Container{{
			Name: "warm", Image: "registry.example.com/warm:3",
			Resources: corev1.ResourceRequirements{
				Limits: corev1.ResourceList{
					corev1.ResourceMemory: resource.MustParse("16Mi")}},
		}}
	})
	c.after(3 * time.Minute)
	w.setReady(0)
	c.update(w.objects())
	born := createdAt(c.now)
	backoff := 10 * time.Second
	for restarts := int32(1); restarts <= 7; restarts++ {
		pod := w.pod(0, "n1", born, initKilled(restarts))
		c.update(pod)
		c.after(5 * time.Second)
		c.emit(inventory.Observation{
			Kind: inventory.Observed, Source: "cadvisor", At: c.now,
			Entity: inventory.CoreID(kube.KindPod, pod.Namespace,
				pod.Name),
			Attributes: map[string]inventory.Value{
				kube.AttrPodMemoryPeak: inventory.Number(
					16.3 * (1 << 20))},
		})
		c.after(backoff)
		backoff = min(2*backoff, 5*time.Minute)
	}
}

// initKilled is an init container backing off after a run that ended
// with a bare exit code 137.
func initKilled(restarts int32) podState {
	return func(c *cluster, pod *corev1.Pod) {
		initCrashLoop("", restarts)(c, pod)
		last := pod.Status.InitContainerStatuses[0].
			LastTerminationState.Terminated
		last.ExitCode = 137
	}
}
