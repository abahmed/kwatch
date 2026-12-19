package scenarios

import (
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// negativeQuotaScenarios hold look-alikes of a quota that is used up.
func negativeQuotaScenarios() []scenario {
	return []scenario{negQuotaSurge()}
}

// negQuotaSurge: a rolling update asks for one surge pod while the
// compute quota is full; one refusal is logged, the old pod ends and
// the retry is admitted seconds later. Nothing for people to do.
func negQuotaSurge() scenario {
	return scenario{
		expect: expectation{
			Name: "quota-surge-refused-once-then-admitted",
			Description: "A rolling update's surge pod is refused once " +
				"by a full quota, then admitted as an old pod ends.",
			Quiet: true, Tail: duration(30 * time.Minute),
		},
		build: buildNegQuotaSurge,
	}
}

func buildNegQuotaSurge(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("analytics", "ingest",
		"registry.example.com/ingest:4.0", 2)
	c.list(w.objects())
	old := []*corev1.Pod{w.pod(0, "n1"), w.pod(1, "n1")}
	c.list(old[0], old[1], clusterQuota(c, "3", "4"))
	c.after(time.Minute)
	rs := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/ingest:4.1"
	})
	c.update(w.deployment)
	c.create(rs)
	c.create(w.pod(0, "n1", startedNow, notReady))
	c.update(clusterQuota(c, "4", "4"))
	message := fmt.Sprintf("Error creating: pods \"%s-b\" is forbidden: "+
		"exceeded quota: %s, requested: requests.cpu=1, used: "+
		"requests.cpu=4, limited: requests.cpu=4", rs.Name,
		c.n("compute-quota"))
	c.warn(c.warningEvent(rs, "ReplicaSet", "FailedCreate", message,
		"replicaset-controller", 1))
	c.after(20 * time.Second)
	c.update(w.pod(0, "n1", startedNow))
	c.remove(old[0])
	c.update(clusterQuota(c, "3", "4"))
	c.after(10 * time.Second)
	c.create(w.pod(1, "n1", startedNow))
	c.remove(old[1])
	w.setReady(2)
	c.update(w.objects())
	c.update(clusterQuota(c, "2", "4"))
}
