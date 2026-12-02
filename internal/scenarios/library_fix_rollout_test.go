package scenarios

import (
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// fixRolloutScenarios are fix rollouts on a workload that has been
// failing for a long time.
func fixRolloutScenarios() []scenario {
	return []scenario{fixRolloutAlsoFails(), fixRolloutWorksLate()}
}

// startupCrash is the crash both versions of the workload die of.
const startupCrash = "Unhandled exception. System.InvalidOperationException:" +
	" connection string 'Default' not found"

// fixRolloutAlsoFails: a single-replica Deployment behind a Service has
// crash-looped for a long time. Someone rolls out a new version to fix
// it; the new pod crashes the same way, so the rollout never finishes
// and the old ReplicaSet keeps its pod. The thread hears of the rollout
// and, ten minutes later, once that it did not help. The cause stays
// the Deployment: neither a pod of it, nor its new revision.
func fixRolloutAlsoFails() scenario {
	return scenario{
		expect: expectation{
			Name: "fix-rollout-also-fails",
			Description: "A fix rollout of a long crash-looping " +
				"Deployment crashes the same way; the thread hears of " +
				"the rollout and once that it still fails.",
			Root: "deployment/shop/orders", Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{"node//n1", "node//n2",
				"service/shop/orders"},
			Tail: duration(5 * time.Minute),
		},
		build: buildFixRollout,
	}
}

func buildFixRollout(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "orders",
		"registry.example.com/orders:1.6", 1)
	w.setReady(0)
	unavailable(c, w.deployment)
	svc := clusterService(c, "shop", "orders", 8080)
	old := w.pod(0, "n1", crashLoop(139, "Error", startupCrash, 40))
	c.list(w.objects())
	c.list(svc, portSlice(c, "shop", "orders", 8080, false, old))
	c.list(old)
	restarts := int32(40)
	for range 8 {
		c.after(3 * time.Minute)
		restarts++
		crashLoop(139, "Error", startupCrash, restarts)(c, old)
		c.update(old)
	}
	oldRS := w.replicaSet
	fix := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/orders:1.7"
	})
	w.deployment.Annotations = map[string]string{revisionAnnotation: "5"}
	w.deployment.Status.Replicas, w.deployment.Status.UpdatedReplicas = 2, 1
	w.deployment.Status.UnavailableReplicas = 2
	editedBy(c, w.deployment, "alice")
	c.update(w.deployment)
	c.create(fix)
	c.after(time.Second)
	fresh := w.pod(0, "n2", startedNow, notReady)
	c.create(fresh)
	c.update(portSlice(c, "shop", "orders", 8080, false, old, fresh))
	c.after(time.Minute)
	stalled(c, w.deployment, fix.Name)
	c.update(oldRS)
	crashOldAndNew(c, old, fresh, restarts)
}

// crashOldAndNew keeps the old and the new pod crash-looping for 15 minutes.
func crashOldAndNew(c *cluster, old, fresh *corev1.Pod, restarts int32) {
	for i := range int32(8) {
		crashLoop(139, "Error", startupCrash, restarts+i+1)(c, old)
		crashLoop(139, "Error", startupCrash, i+1)(c, fresh)
		c.update(old, fresh)
		c.after(2 * time.Minute)
	}
}

// unavailable marks the Deployment without minimum availability.
func unavailable(c *cluster, d *appsv1.Deployment) {
	d.Status.Conditions = []appsv1.DeploymentCondition{{
		Type: appsv1.DeploymentAvailable, Status: corev1.ConditionFalse,
		Reason:             "MinimumReplicasUnavailable",
		LastTransitionTime: metav1.NewTime(c.now.Add(-time.Hour)),
	}}
}

// stalled marks the rollout of rs past its progress deadline.
func stalled(c *cluster, d *appsv1.Deployment, rs string) {
	unavailable(c, d)
	d.Status.Conditions = append(d.Status.Conditions,
		appsv1.DeploymentCondition{
			Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse,
			Reason: "ProgressDeadlineExceeded",
			Message: "ReplicaSet \"" + rs + "\" has timed out " +
				"progressing.",
			LastTransitionTime: metav1.NewTime(c.now)})
	c.update(d)
}

// fixRolloutWorksLate: a two-replica Deployment has crash-looped for two
// hours when someone rolls out a fix. The new pods come up one at a
// time, each old pod going as its successor is ready, within a minute.
// The thread hears of the rollout once, then the resolve: the old pods
// going away and the new ones starting are no further posts.
func fixRolloutWorksLate() scenario {
	return scenario{
		expect: expectation{
			Name: "fix-rollout-works-late",
			Description: "A fix rollout of a Deployment crash-looping " +
				"for two hours replaces its pods one by one; the " +
				"thread hears of the rollout once and then the resolve.",
			Root: "deployment/shop/api-service", Tier: "notify",
			MaxMessages:  3,
			MustNotBlame: []string{"node//n1", "node//n2"},
			Tail:         duration(10 * time.Minute),
		},
		build: buildFixRolloutWorksLate,
	}
}

func buildFixRolloutWorksLate(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "api-service",
		"registry.example.com/api-service:3.1", 2)
	w.setReady(0)
	c.list(w.objects())
	nodes := []string{"n1", "n2"}
	c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	for restarts := int32(1); restarts <= 40; restarts++ {
		for i, node := range nodes {
			c.update(w.pod(i, node, crashLoop(1, "Error",
				startupCrash, restarts)))
		}
		c.after(3 * time.Minute)
	}
	old := []*corev1.Pod{w.pod(0, "n1"), w.pod(1, "n2")}
	fix := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/api-service:3.2"
	})
	w.deployment.Annotations = map[string]string{revisionAnnotation: "7"}
	editedBy(c, w.deployment, "alice")
	c.update(w.deployment)
	c.create(fix)
	for i, node := range nodes {
		c.create(w.pod(i, node, startedNow, notReady))
		c.after(20 * time.Second)
		c.update(w.pod(i, node, startedNow))
		c.remove(old[i])
		w.setReady(int32(i + 1))
		c.update(w.objects())
		c.after(10 * time.Second)
	}
}
