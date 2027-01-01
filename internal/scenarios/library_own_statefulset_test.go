package scenarios

import (
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// ownStatefulSetScenarios are kwatch's own StatefulSet at work: a
// replica that is not caught up with the leader is not ready, which is
// how a rolling update waits for a copy that can take over.
func ownStatefulSetScenarios() []scenario {
	return []scenario{ownStatefulSetRollingUpdate()}
}

// ownStatefulSetRollingUpdate: kwatch's three replicas roll to a new
// revision, each new pod unready until its copy caught up, and then a
// fourth replica syncs from the start for three minutes. It is how
// kwatch updates and grows, not news.
func ownStatefulSetRollingUpdate() scenario {
	return scenario{
		expect: expectation{
			Name: "own-statefulset-rolling-update",
			Description: "kwatch's own StatefulSet rolls to a new " +
				"revision with every new replica unready until it " +
				"caught up, then a new standby syncs for three minutes.",
			Quiet: true, Tail: duration(15 * time.Minute),
		},
		build: buildOwnStatefulSetRollingUpdate,
	}
}

func buildOwnStatefulSetRollingUpdate(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"),
		c.node("n3", "zone-a"))
	c.list(&corev1.Namespace{ObjectMeta: c.meta("", "kwatch")})
	sts := ownKwatchSet(c)
	c.list(sts)
	for i := range 3 {
		c.list(ownReplica(c, sts, i, "kwatch-a"))
	}
	c.after(5 * time.Minute)
	sts = sts.DeepCopy()
	sts.Generation, sts.Status.ObservedGeneration = 2, 2
	sts.Spec.Template.Spec.Containers[0].Image =
		"registry.example.com/kwatch:2.1.0"
	sts.Status.UpdateRevision, sts.Status.UpdatedReplicas = "kwatch-b", 0
	c.update(sts.DeepCopy())
	for i := 2; i >= 0; i-- {
		ownReplicaCatchesUp(c, sts, i, 40*time.Second)
	}
	sts.Status.CurrentRevision = "kwatch-b"
	c.update(sts.DeepCopy())
	c.after(5 * time.Minute)
	replicas := int32(4)
	sts.Spec.Replicas = &replicas
	sts.Generation, sts.Status.ObservedGeneration = 3, 3
	c.update(sts.DeepCopy())
	ownReplicaCatchesUp(c, sts, 3, 3*time.Minute)
}

// ownKwatchSet is kwatch's own StatefulSet of three ready replicas.
func ownKwatchSet(c *cluster) *appsv1.StatefulSet {
	meta := clusterMeta(c, "kwatch", "kwatch", "sts")
	replicas := int32(3)
	labels := map[string]string{"app.kubernetes.io/name": "kwatch",
		"app.kubernetes.io/instance": "kwatch"}
	sts := &appsv1.StatefulSet{
		ObjectMeta: meta,
		Spec: appsv1.StatefulSetSpec{
			Replicas: &replicas, ServiceName: "kwatch-replicas",
			PodManagementPolicy: appsv1.ParallelPodManagement,
			MinReadySeconds:     10,
			Selector:            &metav1.LabelSelector{MatchLabels: labels},
			Template: podTemplate(labels,
				"registry.example.com/kwatch:2.0.0"),
		},
	}
	sts.Generation, sts.Status.ObservedGeneration = 1, 1
	sts.Status.Replicas, sts.Status.ReadyReplicas = 3, 3
	sts.Status.AvailableReplicas, sts.Status.CurrentReplicas = 3, 3
	sts.Status.CurrentRevision, sts.Status.UpdateRevision = "kwatch-a",
		"kwatch-a"
	sts.Status.UpdatedReplicas = 3
	return sts
}

// ownReplica is replica i of sts on revision.
func ownReplica(
	c *cluster, sts *appsv1.StatefulSet, i int, revision string,
	states ...podState,
) *corev1.Pod {
	pod := operatorBroker(c, sts, i, "n"+itoa(i%3+1), states...)
	pod.Labels = map[string]string{"controller-revision-hash": revision}
	for k, v := range sts.Spec.Template.Labels {
		pod.Labels[k] = v
	}
	pod.UID = types.UID(pod.Name + "-" + revision)
	return pod
}

// ownReplicaCatchesUp replaces replica i with one on the update
// revision that answers 503 to its readiness probe until its copy has
// caught up after wait, and counts it in the StatefulSet's status.
func ownReplicaCatchesUp(
	c *cluster, sts *appsv1.StatefulSet, i int, wait time.Duration,
) {
	revision := sts.Status.UpdateRevision
	if i < int(sts.Status.Replicas) {
		c.remove(ownReplica(c, sts, i, sts.Status.CurrentRevision))
		sts.Status.ReadyReplicas--
		sts.Status.AvailableReplicas--
	} else {
		sts.Status.Replicas++
	}
	c.update(sts.DeepCopy())
	c.after(5 * time.Second)
	fresh := ownReplica(c, sts, i, revision, startedNow, notReady)
	c.create(fresh)
	for n, end := int32(1), c.now.Add(wait); c.now.Before(end); n++ {
		c.after(10 * time.Second)
		ev := c.warningEvent(fresh, "Pod", "Unhealthy",
			"Readiness probe failed: HTTP probe failed with "+
				"statuscode: 503", "kubelet", n)
		ev.InvolvedObject.FieldPath = "spec.containers{app}"
		c.warn(ev)
	}
	ready := ownReplica(c, sts, i, revision, readyJustNow)
	ready.CreationTimestamp = fresh.CreationTimestamp
	c.update(ready)
	sts.Status.ReadyReplicas++
	c.after(10 * time.Second)
	sts.Status.AvailableReplicas++
	sts.Status.UpdatedReplicas++
	c.update(sts.DeepCopy())
}
