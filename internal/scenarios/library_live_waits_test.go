package scenarios

import (
	"time"

	storagev1 "k8s.io/api/storage/v1"

	corev1 "k8s.io/api/core/v1"
)

// liveWaitScenarios are faults of a real cluster in which a pod waits
// for something other than the scheduler. The answers were written
// before the run.
func liveWaitScenarios() []scenario {
	return []scenario{liveNodeChosenVolumeRefused()}
}

// liveNodeChosenVolumeRefused: the scheduler chose a node for the pod
// and waits for its volume, which the provisioner refuses. It writes the
// node to the pod's status and no scheduling condition.
func liveNodeChosenVolumeRefused() scenario {
	return scenario{
		expect: g2Exp("live-node-chosen-volume-refused",
			"A pod has a node chosen by the scheduler and waits for a "+
				"claim whose access mode the provisioner refuses.",
			"persistentvolumeclaim/shop/shared", "notify",
			"node//n1", "scheduler//kube-scheduler").
			budget(1).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.list(scheduleClass(c, "standard",
				storagev1.VolumeBindingWaitForFirstConsumer))
			c.after(5 * time.Minute)
			claim := scheduleClaim(c, "shop", "shared", "standard")
			c.create(claim)
			w := c.deployment("shop", "web",
				"registry.example.com/web:1", 1)
			storageMount(w, claim.Name)
			w.setReady(0)
			c.create(w.objects())
			c.create(w.pod(0, "", notScheduled,
				func(c *cluster, pod *corev1.Pod) {
					pod.Status.NominatedNodeName = c.n("n1")
				}))
			for m := int32(1); m <= 6; m++ {
				c.warn(c.warningEvent(claim, "PersistentVolumeClaim",
					"ProvisioningFailed", "failed to provision volume "+
						"with StorageClass \"standard\": NodePath only "+
						"supports ReadWriteOnce access modes",
					"example.com/local-path", m))
				c.after(time.Minute)
			}
		},
	}
}
