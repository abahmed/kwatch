package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// helmGivesUpOnSlowPull: an upgrade makes a pod whose image takes a quarter
// of an hour to pull; the upgrade's wait gives up before that and Helm marks
// the revision failed. The release only waited: it broke nothing.
func helmGivesUpOnSlowPull() scenario {
	return scenario{
		expect: expectation{
			Name: "helm-gives-up-on-slow-pull",
			Description: "A Helm upgrade fails because its new pod is " +
				"still pulling a large image: one incident on the " +
				"workload, and the release is not blamed for it.",
			Root: "deployment/shop/service-b", Tier: "notify",
			MaxMessages: 2, MustNotBlame: []string{
				"node//n1", "helmrelease/shop/service-b"},
			Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			w := helmWorkload(c, "service-b")
			c.after(2 * time.Minute)
			began := c.now
			helmRevisionsAt(c, "shop", "service-b", began, time.Time{},
				upgradeTo("pending-upgrade")...)
			rs := w.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Image = "registry.example.com/big:1.1"
			})
			c.update(w.deployment)
			c.create(rs)
			pulling := w.pod(0, "n1", startedNow, pullingImage)
			c.create(pulling)
			c.after(10 * time.Minute)
			helmRevisionsAt(c, "shop", "service-b", began, c.now,
				upgradeTo("failed")...)
			c.after(5 * time.Minute)
			c.update(w.pod(0, "n1", startedNow))
			// The same upgrade again has nothing left to wait for.
			c.after(time.Minute)
			helmRevisionsAt(c, "shop", "service-b", c.now, c.now,
				append(upgradeTo("failed"), "deployed")...)
		},
	}
}

// helmInstallGivesUpOnSlowPull: a first install whose pod is still pulling
// its image when helm install --wait gives up. No earlier version serves,
// and nothing but the image is awaited.
func helmInstallGivesUpOnSlowPull() scenario {
	return scenario{
		expect: expectation{
			Name: "helm-install-gives-up-on-slow-pull",
			Description: "A first Helm install fails because its pod " +
				"is still pulling a large image: one incident on the " +
				"workload, and the release is not blamed for it.",
			Root: "deployment/shop/service-b", Tier: "notify",
			MaxMessages: 2, MustNotBlame: []string{
				"node//n1", "helmrelease/shop/service-b"},
			Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(2 * time.Minute)
			began := c.now
			helmRevisionsAt(c, "shop", "service-b", began, time.Time{},
				"pending-install")
			w := c.deployment("shop", "service-b",
				"registry.example.com/big:1.0", 1)
			w.deployment.Labels = mergeLabels(w.deployment.Labels,
				map[string]string{
					"app.kubernetes.io/instance": c.n("service-b")})
			w.deployment.Annotations = mergeLabels(
				w.deployment.Annotations,
				map[string]string{helmReleaseAnnotation: c.n("service-b")})
			w.deployment.CreationTimestamp = metav1.NewTime(c.now)
			w.replicaSet.CreationTimestamp = metav1.NewTime(c.now)
			w.setReady(0)
			c.create(w.deployment)
			c.create(w.replicaSet)
			c.create(w.pod(0, "n1", startedNow, pullingImage))
			c.after(5 * time.Minute)
			helmRevisionsAt(c, "shop", "service-b", began, c.now,
				"failed")
			c.after(10 * time.Minute)
			w.setReady(1)
			c.update(w.pod(0, "n1", startedNow))
			c.update(w.objects())
		},
	}
}

// pullingImage is a pod whose network and volumes are ready and which only
// waits for its image.
func pullingImage(c *cluster, pod *corev1.Pod) {
	creating(c, pod)
	pod.Status.Conditions = append(pod.Status.Conditions,
		corev1.PodCondition{Type: "PodReadyToStartContainers",
			Status:             corev1.ConditionTrue,
			LastTransitionTime: metav1.NewTime(c.now)})
}
