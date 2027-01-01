package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// probeLivenessPortAnsweredBefore: api serves on 8080, which it
// declares, and answers its liveness probe on an admin port, 8081,
// which it does not. Both replicas run for half an hour without a
// kill: had nothing answered on 8081, the kubelet would have killed
// them within a minute. Then one replica's liveness probe is refused
// and the kubelet restarts it every two minutes, while the other keeps
// running on the same port with the same template. The probe's port is
// not why: nothing is known to be.
func probeLivenessPortAnsweredBefore() scenario {
	return scenario{
		expect: expectation{
			Name: "probe-undeclared-liveness-port-answered-before",
			Description: "Both replicas run for half an hour through an " +
				"undeclared liveness probe port; then one replica's " +
				"liveness probe is refused and it keeps restarting.",
			Root: rootUnknown, Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: buildProbeLivenessPortAnsweredBefore,
	}
}

func buildProbeLivenessPortAnsweredBefore(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "api", "registry.example.com/api:5", 2)
	configTemplate(w, livenessPort(8081))
	c.list(w.objects())
	c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	c.after(30 * time.Minute)
	ran := 30 * time.Minute
	for restarts := int32(1); restarts <= 8; restarts++ {
		pod := w.pod(0, "n1", killedByLivenessAfter(restarts, ran))
		ev := c.warningEvent(pod, "Pod", "Unhealthy",
			"Liveness probe failed: Get \"http://10.244.0.9:8081/"+
				"healthz\": dial tcp 10.244.0.9:8081: connect: "+
				"connection refused", "kubelet", 3*restarts)
		ev.InvolvedObject.FieldPath = "spec.containers{app}"
		c.warn(ev)
		c.update(pod)
		c.after(2 * time.Minute)
		ran = 2 * time.Minute
	}
}

// killedByLivenessAfter is killedByLiveness for a run that lasted ran;
// the container runs again since a few seconds.
func killedByLivenessAfter(restarts int32, ran time.Duration) podState {
	return func(c *cluster, pod *corev1.Pod) {
		killedByLiveness(restarts)(c, pod)
		status := &pod.Status.ContainerStatuses[0]
		last := status.LastTerminationState.Terminated
		last.StartedAt = metav1.NewTime(c.now.Add(-ran))
		if run := status.State.Running; run != nil {
			run.StartedAt = metav1.NewTime(c.now.Add(-5 * time.Second))
		}
	}
}
