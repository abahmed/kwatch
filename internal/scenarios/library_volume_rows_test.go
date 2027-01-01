package scenarios

import (
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"time"
)

// volumeRowScenarios are the storage look-alikes of drivers and volumes:
// a provisioner down beside a claim that waits for its pod by design or
// behind the node that runs it, a snapshot held by something other than
// a restoring claim, a shared claim beside an attachment error, a
// storage plugin beside a network error.
func volumeRowScenarios() []scenario {
	return []scenario{
		waitingClaimBesideDownProvisioner(),
		chosenClaimBesideLostProvisionerNode(),
		snapshotStuckBesideBoundClaim(),
		multiAttachBesideSharedClaim(),
		storagePluginBesideNetworkError(),
	}
}

// waitingClaimBesideDownProvisioner: the CSI controller of a
// WaitForFirstConsumer class has crash-looped for twenty minutes, its
// own incident. A new database pod is Pending because no node has CPU
// for it; its claim is Pending only because such a claim waits for its
// pod to be placed. The provisioner is never asked; CPU is why the pod
// waits.
func waitingClaimBesideDownProvisioner() scenario {
	return scenario{
		expect: expectation{
			Name: "wffc-claim-pending-behind-cpu-provisioner-down",
			Description: "A CSI controller crash-loops; later a pod " +
				"whose WaitForFirstConsumer claim waits for it to be " +
				"placed is Pending for want of CPU.",
			Root:       "deployment/kube-system/block-csi-controller",
			OtherRoots: []string{"scheduling//Insufficient cpu"},
			Tier:       "notify", MaxMessages: 4,
		},
		build: buildWaitingClaim,
	}
}

func buildWaitingClaim(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	class := scheduleClass(c, "gp", "WaitForFirstConsumer")
	class.Provisioner = "block.csi.example.com"
	c.list(class)
	ctl := c.deployment("kube-system", "block-csi-controller",
		"registry.example.com/block-csi-driver:1.30", 2)
	c.list(ctl.objects())
	c.list(ctl.pod(0, "n1"), ctl.pod(1, "n2"))
	c.after(time.Minute)
	for n := int32(1); n <= 30; n++ {
		for i, node := range []string{"n1", "n2"} {
			c.update(ctl.pod(i, node, crashLoop(2, "Error",
				"panic: failed to load the cloud config", n)))
		}
		ctl.setReady(0)
		c.update(ctl.objects())
		c.after(time.Minute)
		if n != 20 {
			continue
		}
		claim := scheduleClaim(c, "data", "orders-db", "gp")
		c.create(claim)
		db := c.deployment("data", "orders-db",
			"registry.example.com/postgres:16", 1)
		storageMount(db, claim.Name)
		db.setReady(0)
		c.create(db.objects())
		c.create(db.pod(0, "", pendingUnscheduled(insufficientCPU)))
	}
}

// chosenClaimBesideLostProvisionerNode: both pods of the CSI controller
// of a WaitForFirstConsumer class run on n1, which stops reporting. The
// scheduler then places a new database pod on n2, so its claim names n2
// and the provisioner is asked for a volume nobody makes. The chain pod,
// claim, controller ends at the lost node, not at the controller.
func chosenClaimBesideLostProvisionerNode() scenario {
	return scenario{
		expect: expectation{
			Name: "wffc-claim-node-chosen-provisioner-node-lost",
			Description: "Both pods of a CSI controller run on a node " +
				"that stops reporting; a WaitForFirstConsumer claim " +
				"whose pod was placed then waits for its volume.",
			Root: "node//n1", Tier: "page", MaxMessages: 3,
			MustNotBlame: []string{
				"deployment/kube-system/block-csi-controller"},
			Tail: duration(20 * time.Minute),
		},
		build: buildChosenClaim,
	}
}

// volumeBindingWait is the scheduler's error for a pod placed on a node
// whose WaitForFirstConsumer claim gets no volume in time.
const volumeBindingWait = "running PreBind plugin \"VolumeBinding\": " +
	"binding volumes: context deadline exceeded"

func buildChosenClaim(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	class := scheduleClass(c, "gp", "WaitForFirstConsumer")
	class.Provisioner = "block.csi.example.com"
	c.list(class)
	ctl := c.deployment("kube-system", "block-csi-controller",
		"registry.example.com/block-csi-driver:1.30", 2)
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
	claim.Annotations = map[string]string{
		"volume.kubernetes.io/selected-node": c.n("n2")}
	c.create(claim)
	db := c.deployment("data", "orders-db",
		"registry.example.com/postgres:16", 1)
	storageMount(db, claim.Name)
	db.setReady(0)
	c.create(db.objects())
	c.create(db.pod(0, "", pendingUnscheduled(volumeBindingWait)))
	c.after(6 * time.Minute)
}

// snapshotStuckBesideBoundClaim: claim restore-data was restored from
// snapshot nightly a week ago and has been Bound since. The snapshot is
// deleted; its deletion hangs because the driver cannot delete the
// backing snapshot. Only a Pending claim being restored pins a snapshot
// (the snapshot then carries the as-source protection finalizer); the
// Bound claim is not the cause.
func snapshotStuckBesideBoundClaim() scenario {
	return scenario{
		expect: expectation{
			Name: "snapshot-delete-stuck-beside-bound-restored-claim",
			Description: "A deleted VolumeSnapshot stays Terminating " +
				"because its driver cannot delete the backing " +
				"snapshot; a claim restored from it a week ago is " +
				"Bound.",
			Root: "volumesnapshot.snapshot.storage.k8s.io/shop/nightly",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{
				"persistentvolumeclaim/shop/restore-data"},
			Tail: duration(10 * time.Minute),
		},
		build: buildSnapshotStuck,
	}
}

func buildSnapshotStuck(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	c.list(scheduleClass(c, "standard", "Immediate"))
	claim := storageBoundClaim(c, "shop", "restore-data", "standard",
		"20Gi", "pv-restore-data")
	group := "snapshot.storage.k8s.io"
	claim.Spec.DataSource = &corev1.TypedLocalObjectReference{
		APIGroup: &group, Kind: "VolumeSnapshot", Name: c.n("nightly")}
	claim.CreationTimestamp = metav1.NewTime(c.now.Add(-7 * 24 * time.Hour))
	c.list(claim)
	snap := gap6Snapshot(c, "nightly", map[string]any{"readyToUse": true})
	snap.SetDeletionTimestamp(&metav1.Time{Time: c.now.Add(-time.Hour)})
	snap.SetFinalizers([]string{"snapshot.storage.kubernetes.io/" +
		"volumesnapshot-bound-protection"})
	c.list(snap)
	for m := int32(1); m <= 4; m++ {
		c.after(15 * time.Minute)
		g2Event(c, snap, "VolumeSnapshot", "SnapshotDeleteError",
			"Failed to delete snapshot content: rpc error: code = "+
				"Internal desc = Could not delete snapshot ID snap-0abc: "+
				"the snapshot is currently in use by image-0123",
			"snapshot-controller", m)
	}
}

// multiAttachBesideSharedClaim: pod api mounts two claims: its own
// ReadWriteOnce "data" and a ReadWriteMany "shared" that the two web pods
// on n1 and n3 mount too. api's old pod on n1 is gone but pv-data is
// still attached to n1. The new api pod on n2 gets the multi-attach
// error for pv-data. n1's attachment holds it; the web pods only share
// the ReadWriteMany claim, which many nodes may attach.
func multiAttachBesideSharedClaim() scenario {
	return scenario{
		expect: expectation{
			Name: "multi-attach-beside-shared-rwx-claim",
			Description: "A pod's ReadWriteOnce volume is still " +
				"attached to the node of its old pod; other pods " +
				"share a ReadWriteMany claim it mounts too.",
			Root: "node//n1",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/web"},
			Tail:         duration(time.Minute),
		},
		build: buildMultiAttachShared,
	}
}

func buildMultiAttachShared(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"),
		c.node("n3", "zone-a"))
	data := storageBoundClaim(c, "shop", "data", "fast", "20Gi", "pv-data")
	shared := storageBoundClaim(c, "shop", "shared", "files", "100Gi",
		"pv-shared")
	shared.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{
		corev1.ReadWriteMany}
	c.list(scheduleClass(c, "fast", "Immediate"),
		scheduleClass(c, "files", "Immediate"),
		storageVolume(c, data, "pv-data"),
		storageVolume(c, shared, "pv-shared"), data, shared)
	web := c.deployment("shop", "web", "registry.example.com/web:1", 2)
	mountClaims(c, web, "shared")
	c.list(web.objects())
	c.list(web.pod(0, "n1"), web.pod(1, "n3"))
	api := c.deployment("shop", "api", "registry.example.com/api:1", 1)
	mountClaims(c, api, "data", "shared")
	api.setReady(0)
	c.list(api.objects())
	va := attachmentDeleted(c, "csi-data-n1", c.n("pv-data"), "n1", 0)
	va.DeletionTimestamp = nil
	va.Finalizers = nil
	va.Status.Attached = true
	c.list(va)
	c.after(time.Minute)
	fresh := api.pod(0, "n2", waiting("ContainerCreating", ""))
	c.create(fresh)
	for n := int32(1); n <= 10; n++ {
		c.after(30 * time.Second)
		c.warn(c.warningEvent(fresh, "Pod", "FailedAttachVolume",
			"Multi-Attach error for volume \""+c.n("pv-data")+"\" "+
				"Volume is already exclusively attached to one node "+
				"and can't be attached to another",
			"attachdetach-controller", n))
	}
}

// mountClaims makes claims the volumes of w's pods.
func mountClaims(c *cluster, w *workload, claims ...string) {
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.Volumes = nil
		for _, claim := range claims {
			spec.Volumes = append(spec.Volumes, corev1.Volume{
				Name: claim, VolumeSource: corev1.VolumeSource{
					PersistentVolumeClaim: &corev1.
						PersistentVolumeClaimVolumeSource{
						ClaimName: c.n(claim)}}})
		}
	})
}

// storagePluginBesideNetworkError: the network agent's token expired on
// n1, so new pods there fail sandbox networking ("connection is
// unauthorized"); the agent's own pod stays Running and ready. The CSI
// node plugin on n1 happens to crash-loop too (it cannot reach the
// instance metadata). A storage plugin does not set up pod networking:
// it is not why the sandbox fails.
func storagePluginBesideNetworkError() scenario {
	return scenario{
		expect: expectation{
			Name: "csi-node-plugin-crashes-beside-sandbox-network-error",
			Description: "A CSI node plugin crash-loops on a node " +
				"where a new pod fails sandbox networking because the " +
				"network agent's login expired.",
			Root: "daemonset/kube-system/block-csi-node",
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"pod/kube-system/block-csi-node-n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: buildPluginBesideNetwork,
	}
}

func buildPluginBesideNetwork(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	g2Daemon(c, "kube-system", "net-agent", "n1", "n2")
	ds := blockNodePlugin(c)
	c.list(ds, agentPod(c, ds, "n1"), agentPod(c, ds, "n2"))
	api := c.deployment("shop", "api", "registry.example.com/api:4", 1)
	c.list(api.objects())
	c.after(10 * time.Minute)
	setAgentCounts(ds, 2, 1)
	c.update(ds)
	for round := int32(1); round <= 5; round++ {
		c.update(agentPod(c, ds, "n1", crashLoop(1, "Error",
			"could not get metadata: the instance metadata service is "+
				"not available", round*3)))
		pod := api.pod(0, "n1", waiting("ContainerCreating", ""))
		pod.CreationTimestamp = metav1.NewTime(c.start.Add(10 * time.Minute))
		pod.Status.Phase = corev1.PodPending
		if round == 1 {
			c.create(pod)
		} else {
			c.update(pod)
		}
		c.warn(c.warningEvent(pod, "Pod", "FailedCreatePodSandBox",
			"Failed to create pod sandbox: rpc error: code = Unknown "+
				"desc = failed to setup network for sandbox \"4f1c\": "+
				"plugin type=\""+c.n("net-agent")+"\" failed (add): "+
				"error getting cluster information: connection is "+
				"unauthorized: Unauthorized", "kubelet", round*3))
		c.after(time.Minute)
	}
	c.after(5 * time.Minute)
}

// blockNodePlugin is a CSI node plugin DaemonSet whose container names
// the driver it registers.
func blockNodePlugin(c *cluster) *appsv1.DaemonSet {
	labels := map[string]string{"app": "block-csi-node"}
	ds := &appsv1.DaemonSet{
		ObjectMeta: c.meta("kube-system", "block-csi-node"),
		Spec: appsv1.DaemonSetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: podTemplate(labels,
				"registry.example.com/block-csi-driver:v1.30"),
		},
	}
	ds.Spec.Template.Spec.Containers[0].Args = []string{
		"node", "--driver-name=" + c.n("block.csi.example.com")}
	ds.Generation, ds.Status.ObservedGeneration = 1, 1
	setAgentCounts(ds, 2, 2)
	return ds
}
