package scenarios

import (
	"time"

	storagev1 "k8s.io/api/storage/v1"
)

// provisionerOrderScenarios hold a volume driver's controller and a claim
// whose failures must be put in their order of cause.
func provisionerOrderScenarios() []scenario {
	return []scenario{provCrashAfterRefusal(), provNodeLostThenClaim()}
}

// refusedMessage is what a driver says when it answers a claim and
// refuses it for the cloud account's volume limit.
const refusedMessage = "failed to provision volume with StorageClass " +
	"\"gp\": rpc error: code = ResourceExhausted desc = maximum number " +
	"of volumes (250) in the account is reached"

// provCrashAfterRefusal: the driver answers a claim at minute 1 with the
// account's volume limit. Its controller starts to crash-loop at minute
// 3, after the refusals began. The driver was up when it refused, so the
// limit is the cause and the later crash did not cause the first refusal.
func provCrashAfterRefusal() scenario {
	return scenario{
		expect: expectation{
			Name: "provisioner-crash-after-volume-limit-refusals",
			Description: "A claim is refused for a cloud volume limit; " +
				"two minutes later the driver's controller starts to " +
				"crash-loop.",
			Root: "persistentvolumeclaim/data/orders-db", Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{"deployment/kube-system/" +
				"ebs-csi-controller", "node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: buildProvCrashAfterRefusal,
	}
}

func buildProvCrashAfterRefusal(c *cluster) {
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
	for m := int32(1); m <= 8; m++ {
		c.after(time.Minute)
		c.warn(c.warningEvent(claim, "PersistentVolumeClaim",
			"ProvisioningFailed", refusedMessage, "ebs.csi.example.com", m))
		if m < 3 || m > 7 {
			continue
		}
		for i, node := range []string{"n1", "n2"} {
			c.update(ctl.pod(i, node, crashLoop(1, "Error",
				"leader election lost", m-2)))
		}
		ctl.setReady(0)
		c.update(ctl.objects())
	}
}

// provNodeLostThenClaim: both pods of the volume driver's controller run
// on one node, which stops reporting. A claim created afterwards stays
// Pending because nothing provisions it. The chain claim, controller,
// node ends at the node: one story, not a second incident on the
// controller.
func provNodeLostThenClaim() scenario {
	return scenario{
		expect: expectation{
			Name: "provisioner-pods-on-lost-node-then-new-claim",
			Description: "Both pods of a volume driver's controller " +
				"run on a node that stops reporting; a new claim then " +
				"waits for a volume.",
			Root: "node//n1", Tier: "page", MaxMessages: 3,
			MustNotBlame: []string{"deployment/kube-system/" +
				"ebs-csi-controller"},
			Tail: duration(20 * time.Minute),
		},
		build: buildProvNodeLost,
	}
}

func buildProvNodeLost(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	class := scheduleClass(c, "gp", storagev1.VolumeBindingImmediate)
	class.Provisioner = "ebs.csi.example.com"
	c.list(class)
	ctl := csiController(c)
	c.list(ctl.objects())
	c.list(ctl.pod(0, "n1"), ctl.pod(1, "n1"))
	c.after(time.Hour)
	nodeLose(c, last(c, c.node("n1", "zone-a")))
	c.after(40 * time.Second)
	c.update(ctl.pod(0, "n1", notReady), ctl.pod(1, "n1", notReady))
	ctl.setReady(0)
	c.update(ctl.objects())
	c.after(2 * time.Minute)
	claim := scheduleClaim(c, "data", "orders-db", "gp")
	c.create(claim)
	db := c.deployment("data", "orders-db",
		"registry.example.com/postgres:16", 1)
	storageMount(db, claim.Name)
	db.setReady(0)
	c.create(db.objects())
	c.create(db.pod(0, "", pendingUnscheduled("0/2 nodes are available: "+
		"pod has unbound immediate PersistentVolumeClaims. preemption: "+
		"0/2 nodes are available: 2 Preemption is not helpful for "+
		"scheduling.")))
	c.after(6 * time.Minute)
}
