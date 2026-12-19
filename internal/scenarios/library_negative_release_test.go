package scenarios

import (
	"time"

	storagev1 "k8s.io/api/storage/v1"
)

// negativeReleaseScenarios hold look-alikes of a failed Helm release.
func negativeReleaseScenarios() []scenario {
	return []scenario{negHelmFailedNodeLost(),
		negProvisionerDownWaitsForConsumer(),
		negProvisionerScaledAfterRefusal()}
}

// negHelmFailedNodeLost: an upgrade of release service-b fails on a hook
// and leaves its Deployment untouched. A minute later the node its only
// pod runs on stops reporting. The pod's failure came after the failed
// revision but has nothing to do with it: the node is the root.
func negHelmFailedNodeLost() scenario {
	return scenario{
		expect: expectation{
			Name: "helm-upgrade-failed-then-node-lost",
			Description: "A Helm upgrade fails on a hook without " +
				"touching the Deployment; a minute later the node " +
				"running its pod stops reporting.",
			Root: "node//n1", Tier: "page", MaxMessages: 4,
			Unrelated:    []string{"helmrelease/shop/service-b"},
			MustNotBlame: []string{"deployment/shop/service-b"},
			Tail:         duration(20 * time.Minute),
		},
		build: buildNegHelmNodeLost,
	}
}

func buildNegHelmNodeLost(c *cluster) {
	w := helmWorkload(c, "service-b")
	c.after(2 * time.Minute)
	helmRevisionsAt(c, "shop", "service-b", c.now, c.now,
		upgradeTo("failed")...)
	c.after(time.Minute)
	nodeLose(c, last(c, c.node("n1", "zone-a")))
	c.after(40 * time.Second)
	c.update(w.pod(0, "n1", notReady))
	w.setReady(0)
	c.update(w.objects())
}

// negProvisionerDownWaitsForConsumer: the volume driver's controller is
// scaled to zero for maintenance, and a claim of its WaitForFirstConsumer
// class is Pending by design because its pod cannot be scheduled: no node
// has the memory it asks. Provisioning has not been asked for yet; the
// scheduler's capacity is the root, not the controller.
func negProvisionerDownWaitsForConsumer() scenario {
	return scenario{
		expect: expectation{
			Name: "provisioner-scaled-down-claim-waits-for-consumer",
			Description: "A volume driver's controller has no ready " +
				"pods while a WaitForFirstConsumer claim waits for a " +
				"pod that no node has the memory to run.",
			Root: "scheduling//Insufficient memory", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"deployment/kube-system/" +
				"ebs-csi-controller", "persistentvolumeclaim/data/orders-db"},
			Tail: duration(10 * time.Minute),
		},
		build: buildNegProvisionerWait,
	}
}

func buildNegProvisionerWait(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	class := scheduleClass(c, "gp", storagev1.VolumeBindingWaitForFirstConsumer)
	class.Provisioner = "ebs.csi.example.com"
	c.list(class)
	ctl := csiController(c)
	ctl.deployment.Spec.Replicas = new(int32)
	ctl.setReady(0)
	c.list(ctl.objects())
	c.after(time.Hour)
	claim := scheduleClaim(c, "data", "orders-db", "gp")
	c.create(claim)
	db := c.deployment("data", "orders-db",
		"registry.example.com/postgres:16", 1)
	storageMount(db, claim.Name)
	db.setReady(0)
	c.create(db.objects())
	c.create(db.pod(0, "", pendingUnscheduled("0/2 nodes are available: "+
		"2 Insufficient memory. preemption: 0/2 nodes are available: "+
		"2 No preemption victims found for incoming pod.")))
	c.after(6 * time.Minute)
}

// negProvisionerScaledAfterRefusal: a claim cannot get a volume because
// the cloud account reached its volume limit, which the driver's error
// says. Eight minutes after the refusals began, someone scales the
// driver's controller to zero. The controller did not cause the first
// refusals: the claim, with the limit in its message, stays the root.
func negProvisionerScaledAfterRefusal() scenario {
	return scenario{
		expect: expectation{
			Name: "provisioner-scaled-down-after-volume-limit-refusals",
			Description: "A claim is refused for a cloud volume limit; " +
				"eight minutes later the driver's controller is scaled " +
				"to zero.",
			Root: "persistentvolumeclaim/data/orders-db", Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{"deployment/kube-system/" +
				"ebs-csi-controller", "node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: buildNegProvisionerLate,
	}
}

func buildNegProvisionerLate(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	class := scheduleClass(c, "gp", storagev1.VolumeBindingImmediate)
	class.Provisioner = "ebs.csi.example.com"
	c.list(class)
	ctl := csiController(c)
	c.list(ctl.objects())
	c.list(ctl.pod(0, "n1"), ctl.pod(1, "n2"))
	c.after(time.Hour)
	claim := scheduleClaim(c, "data", "orders-db", "gp")
	c.create(claim)
	said := "failed to provision volume with StorageClass \"gp\": rpc " +
		"error: code = ResourceExhausted desc = maximum number of " +
		"volumes (250) in the account is reached"
	for m := int32(1); m <= 8; m++ {
		c.after(time.Minute)
		c.warn(c.warningEvent(claim, "PersistentVolumeClaim",
			"ProvisioningFailed", said, "ebs.csi.example.com", m))
	}
	setReplicas(ctl, 0)
	ctl.setReady(0)
	c.update(ctl.objects())
	c.update(ctl.pod(0, "n1", notReady), ctl.pod(1, "n2", notReady))
}
