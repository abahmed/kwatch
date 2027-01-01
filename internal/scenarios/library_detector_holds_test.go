package scenarios

import (
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// detectorHoldScenarios are detectors that must keep a finding through
// a moment that only looks like a change (a stall that moves to another
// resource, a kubelet that does not answer) and must not call a normal,
// slow step a failure (a long rollout, a pod's graceful shutdown, a
// single crash, a CronJob in its controller's zone, a run still going).
func detectorHoldScenarios() []scenario {
	return []scenario{
		nodeStallMovesToCPU(), nodeStallKubeletBlind(),
		statefulSetGracefulRollout(), deploymentLongSteadyRollout(),
		cronRunningRunNotFailed(), oldPodSingleCrash(), cronHostZone(),
		cronHostZoneClocksForward(),
	}
}

// nodeStallMovesToCPU: a node's tasks stall on memory for ten minutes;
// memory then calms while CPU stalls hard for twenty. The memory stall
// is kept through its clearing hold, and the CPU stall that began
// meanwhile takes over once it has lasted: one stall, never healthy in
// between.
func nodeStallMovesToCPU() scenario {
	return scenario{
		expect: expectation{
			Name: "node-stall-moves-to-cpu",
			Description: "A node stalls on memory for ten minutes, then " +
				"on CPU for twenty while memory calms.",
			Root: "node//n1", Tier: "digest", MaxMessages: 2,
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			for range 10 {
				nodeStall(c, "n1", 45, 2)
				c.after(time.Minute)
			}
			for range 20 {
				nodeStall(c, "n1", 2, 60)
				c.after(time.Minute)
			}
			for range 15 {
				nodeStall(c, "n1", 2, 2)
				c.after(time.Minute)
			}
		},
	}
}

// nodeStallKubeletBlind: a node's tasks stall on memory for twelve
// minutes, then its kubelet stops answering for eight and the readings
// are cleared; when it answers again the node still stalls. The stall
// is kept while nobody can read it: one stall, never healthy in
// between.
func nodeStallKubeletBlind() scenario {
	return scenario{
		expect: expectation{
			Name: "node-stall-kubelet-blind",
			Description: "A node stalls on memory; its kubelet does not " +
				"answer for eight minutes and the node still stalls " +
				"when it answers again.",
			Root: "node//n1", Tier: "digest", MaxMessages: 2,
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			for range 12 {
				nodeStall(c, "n1", 45, 2)
				c.after(time.Minute)
			}
			for range 8 {
				kubeletBlind(c, "n1")
				c.after(time.Minute)
			}
			for range 10 {
				nodeStall(c, "n1", 45, 2)
				c.after(time.Minute)
			}
			for range 15 {
				nodeStall(c, "n1", 2, 2)
				c.after(time.Minute)
			}
		},
	}
}

// nodeStall is the share of the last minute a node's tasks stalled on
// memory and on CPU, as its kubelet reports it.
func nodeStall(c *cluster, node string, memory, cpu float64) {
	c.emit(inventory.Observation{
		Kind: inventory.Observed, Source: kube.StatsSource, At: c.now,
		Entity: inventory.CoreID(kube.KindNode, "", c.n(node)),
		Attributes: map[string]inventory.Value{
			kube.AttrMemoryPSI:       inventory.Number(memory),
			kube.AttrCPUPSI:          inventory.Number(cpu),
			kube.AttrKubeletFailures: inventory.Number(0),
		},
	})
}

// kubeletBlind is a node whose kubelet does not answer: its readings
// are cleared and its failed reads counted.
func kubeletBlind(c *cluster, node string) {
	c.emit(inventory.Observation{
		Kind: inventory.Observed, Source: kube.StatsSource, At: c.now,
		Entity: inventory.CoreID(kube.KindNode, "", c.n(node)),
		Attributes: map[string]inventory.Value{
			kube.AttrKubeletFailures: inventory.Number(3),
		},
	})
}

// statefulSetGracefulRollout: a StatefulSet rolls to a new revision.
// The old pod of the first ordinal it replaces has a grace period of
// half an hour and takes twenty minutes to shut down; its replacement
// is ready two minutes after it is gone. The rollout waits on the
// shutdown, as it should: nothing is said.
func statefulSetGracefulRollout() scenario {
	return scenario{
		expect: expectation{
			Name: "statefulset-rollout-graceful-shutdown",
			Description: "A StatefulSet rolls to a new revision; the " +
				"first replaced pod takes twenty minutes of its " +
				"half-hour grace period to shut down.",
			Quiet: true, Tail: duration(10 * time.Minute),
		},
		build: buildStatefulSetGracefulRollout,
	}
}

func buildStatefulSetGracefulRollout(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	sts := gracefulSet(c)
	c.list(sts)
	for i := range 3 {
		c.list(operatorBroker(c, sts, i, "n1"))
	}
	c.after(5 * time.Minute)
	rolled := sts.DeepCopy()
	rolled.Generation, rolled.Status.ObservedGeneration = 2, 2
	rolled.Spec.Template.Spec.Containers[0].Image =
		"registry.example.com/db:5"
	rolled.Status.UpdateRevision = "db-b"
	rolled.Status.UpdatedReplicas = 0
	for i, wait := range []time.Duration{20 * time.Minute,
		10 * time.Second, 10 * time.Second} {
		ordinal := 2 - i
		rolled.Status.CurrentReplicas = int32(2 - i)
		rolled.Status.ReadyReplicas = 2
		rolled.Status.AvailableReplicas = 2
		c.update(rolled.DeepCopy())
		c.update(operatorBroker(c, sts, ordinal, "n1",
			shuttingDown(*sts.Spec.Template.Spec.
				TerminationGracePeriodSeconds)))
		c.after(wait)
		c.remove(operatorBroker(c, sts, ordinal, "n1"))
		c.create(operatorBroker(c, rolled, ordinal, "n2", startedNow,
			notReady))
		rolled.Status.UpdatedReplicas++
		c.update(rolled.DeepCopy())
		c.after(2 * time.Minute)
		c.update(operatorBroker(c, rolled, ordinal, "n2", readyJustNow))
		rolled.Status.ReadyReplicas, rolled.Status.AvailableReplicas = 3, 3
		c.update(rolled.DeepCopy())
	}
	rolled.Status.CurrentRevision = "db-b"
	rolled.Status.CurrentReplicas = 3
	c.update(rolled.DeepCopy())
}

// gracefulSet is a StatefulSet of three ready pods on revision db-a,
// each with half an hour to shut down.
func gracefulSet(c *cluster) *appsv1.StatefulSet {
	meta := clusterMeta(c, "streaming", "db", "sts")
	replicas := int32(3)
	labels := map[string]string{"app": meta.Name}
	grace := int64(1800)
	sts := &appsv1.StatefulSet{
		ObjectMeta: meta,
		Spec: appsv1.StatefulSetSpec{
			Replicas: &replicas, ServiceName: meta.Name,
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: podTemplate(labels, "registry.example.com/db:4"),
		},
	}
	sts.Spec.Template.Spec.TerminationGracePeriodSeconds = &grace
	sts.Generation, sts.Status.ObservedGeneration = 1, 1
	sts.Status.Replicas, sts.Status.ReadyReplicas = 3, 3
	sts.Status.AvailableReplicas, sts.Status.CurrentReplicas = 3, 3
	sts.Status.CurrentRevision, sts.Status.UpdateRevision = "db-a", "db-a"
	sts.Status.UpdatedReplicas = 3
	return sts
}

// shuttingDown is a pod asked to stop now, with grace seconds to do so:
// it is no longer ready while its program finishes.
func shuttingDown(grace int64) podState {
	return func(c *cluster, pod *corev1.Pod) {
		stamp := metav1.NewTime(c.now.Add(time.Duration(grace) *
			time.Second))
		pod.DeletionTimestamp = &stamp
		pod.DeletionGracePeriodSeconds = &grace
		notReady(c, pod)
	}
}

// deploymentLongSteadyRollout: a sixteen-replica Deployment rolls to a
// new image one pod at a time, each new pod ready after two and a half
// minutes: forty minutes of steady progress with one replica short.
// That is the rollout working: nothing is said.
func deploymentLongSteadyRollout() scenario {
	return scenario{
		expect: expectation{
			Name: "deployment-long-steady-rollout",
			Description: "A sixteen-replica Deployment rolls out one " +
				"pod at a time for forty minutes, each new pod ready " +
				"after two and a half minutes.",
			Quiet: true, Tail: duration(15 * time.Minute),
		},
		build: buildDeploymentLongSteadyRollout,
	}
}

func buildDeploymentLongSteadyRollout(c *cluster) {
	const replicas = 16
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "catalog", "registry.example.com/catalog:9",
		replicas)
	c.list(w.objects())
	var old []*corev1.Pod
	for i := range replicas {
		old = append(old, w.pod(i, "n"+itoa(i%2+1)))
		c.list(old[i])
	}
	c.after(5 * time.Minute)
	rs := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/catalog:10"
	})
	rollProgress(w, c, appsv1.DeploymentProgressing, "ReplicaSetUpdated")
	c.update(w.deployment)
	c.create(rs)
	for i := range replicas {
		started := c.now
		c.remove(old[i])
		c.create(w.pod(i, "n"+itoa(i%2+1), startedNow, notReady))
		w.deployment.Status.UpdatedReplicas = int32(i + 1)
		w.deployment.Status.ReadyReplicas = replicas - 1
		w.deployment.Status.AvailableReplicas = replicas - 1
		w.deployment.Status.UnavailableReplicas = 1
		c.update(w.deployment)
		c.after(150 * time.Second)
		c.update(w.pod(i, "n"+itoa(i%2+1), createdAt(started)))
	}
	w.setReady(replicas)
	rollProgress(w, c, appsv1.DeploymentProgressing,
		"NewReplicaSetAvailable")
	c.update(w.deployment)
}
