package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// storageRowScenarios are failures beside a claim, a class or a storage
// driver that look like its doing and are not: an error that says "no
// space" of something else, a claim that bound, a claim that waits for
// its pod by design, a claim held for deletion while still usable.
func storageRowScenarios() []scenario {
	return append([]scenario{
		watchLimitBesideClaim("inotify-limit-go-watch-beside-claim",
			"level=fatal msg=\"config watcher\" error=\"watch "+
				"/etc/broker/conf.d: no space left on device\""),
		watchLimitBesideClaim("inotify-limit-file-watchers-beside-claim",
			"Error: ENOSPC: System limit for number of file watchers "+
				"reached, watch '/app/config'"),
		diskFullOutsideClaim(),
		classRejectedBeforeBound(),
		claimDeletingBesideOwnCrash(),
	}, volumeRowScenarios()...)
}

// watchLimitBesideClaim: a broker mounts one bound claim. It exits on
// start because the node's limit of file watches is used up; Linux
// reports that as ENOSPC ("no space left on device"). The claim has
// room: kwatch has no volume stats for its class. The claim is not the
// cause.
func watchLimitBesideClaim(name, message string) scenario {
	return scenario{
		expect: expectation{
			Name: name,
			Description: "A broker that mounts one claim exits because " +
				"the node's file watch limit is reached, which Linux " +
				"reports as no space left on device.",
			Root: "deployment/messaging/broker",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{
				"persistentvolumeclaim/messaging/broker-log"},
		},
		build: func(c *cluster) {
			w := brokerOnClaim(c, nil)
			storageCrashLoop(c, w, "w1", message, 4)
		},
	}
}

// diskFullOutsideClaim: the same broker mounts its claim at
// /var/lib/broker, and fails to write a scratch file under /tmp, which
// is not on the claim: the node's own disk or the pod's scratch space
// is what is full.
func diskFullOutsideClaim() scenario {
	return scenario{
		expect: expectation{
			Name: "disk-full-path-outside-claim",
			Description: "A broker that mounts one claim exits because " +
				"a write under /tmp, which is not on the claim, finds " +
				"no space left on device.",
			Root: "deployment/messaging/broker",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{
				"persistentvolumeclaim/messaging/broker-log"},
		},
		build: func(c *cluster) {
			w := brokerOnClaim(c, func(spec *corev1.PodSpec) {
				spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{
					Name: "data", MountPath: "/var/lib/broker"}}
			})
			storageCrashLoop(c, w, "w1", "level=fatal msg=\"spool\" "+
				"error=\"write /tmp/spool/000042.tmp: no space left on "+
				"device\"", 4)
		},
	}
}

// brokerOnClaim lists two nodes and a broker on w1 that mounts the bound
// claim broker-log of a class without volume stats; mount, when set,
// edits its pod spec after the claim is mounted.
func brokerOnClaim(c *cluster, mount func(*corev1.PodSpec)) *workload {
	c.list(c.node("w1", "zone-a"), c.node("w2", "zone-a"))
	claim := storageBoundClaim(c, "messaging", "broker-log",
		"shared-files", "8Gi", "pv-broker-log")
	c.list(scheduleClass(c, "shared-files", "Immediate"), claim)
	w := c.deployment("messaging", "broker",
		"registry.example.com/broker:5.0", 1)
	storageMount(w, claim.Name)
	if mount != nil {
		configTemplate(w, mount)
	}
	c.list(w.objects())
	c.list(w.pod(0, "w1"))
	c.after(3 * time.Minute)
	return w
}

// classRejectedBeforeBound: sixteen minutes before kwatch starts, a
// claim's provisioning fails because the class's provisioner Secret is
// missing. The Secret is put back and the claim binds. When kwatch
// starts, the claim is Bound and its pod is Pending for another reason:
// no node has the CPU it asks for. The old error is still in the
// claim's events, but the class no longer rejects anything; CPU is the
// cause.
func classRejectedBeforeBound() scenario {
	return scenario{
		expect: expectation{
			Name: "class-rejects-before-claim-bound-then-cpu",
			Description: "A claim's provisioning failed on a missing " +
				"class Secret before it bound; its pod is now Pending " +
				"for want of CPU.",
			Root: "scheduling//Insufficient cpu",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"storageclass//secure-fast",
				"persistentvolumeclaim/shop/data"},
			Tail: duration(10 * time.Minute),
		},
		build: buildClassRejectedBeforeBound,
	}
}

func buildClassRejectedBeforeBound(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	class := scheduleClass(c, "secure-fast", "Immediate")
	class.Provisioner = "files.csi.example.com"
	claim := storageBoundClaim(c, "shop", "data", "secure-fast", "20Gi",
		"pvc-data-1")
	c.list(class, storageVolume(c, claim, "pvc-data-1"), claim)
	w := c.deployment("shop", "db", "registry.example.com/db:1", 1)
	storageMount(w, claim.Name)
	w.setReady(0)
	c.list(w.objects())
	pod := w.pod(0, "", pendingUnscheduled(insufficientCPU))
	c.list(pod)
	old := c.warningEvent(claim, "PersistentVolumeClaim",
		"ProvisioningFailed", "failed to provision volume with "+
			"StorageClass \""+c.n("secure-fast")+"\": rpc error: code = "+
			"InvalidArgument desc = failed to get secret reference: "+
			"secrets \"provisioner-creds\" not found",
		"files.csi.example.com_csi-controller", 3)
	at := metav1.NewTime(c.now.Add(-16 * time.Minute))
	old.FirstTimestamp, old.LastTimestamp = at, at
	c.warn(old)
	// The pod waits: its creation and the time it became unschedulable
	// stay as they were.
	for n := 0; n < 10; n++ {
		c.after(time.Minute)
		c.update(pod.DeepCopy())
	}
}

// claimDeletingBesideOwnCrash: someone deleted claim "data" while the app
// still mounts it; Kubernetes keeps it (pvc-protection) and the volume
// stays mounted and usable. Twelve minutes later the app starts crashing
// on a nil pointer of its own. The claim held for deletion is not why.
func claimDeletingBesideOwnCrash() scenario {
	return scenario{
		expect: expectation{
			Name: "claim-deleting-beside-own-crash",
			Description: "A claim the app still mounts is held for " +
				"deletion; later the app crash-loops on a nil pointer " +
				"of its own.",
			Root: "deployment/shop/api",
			// The claim held for deletion is a problem of its own; it
			// does not explain the crash.
			OtherRoots: []string{"persistentvolumeclaim/shop/data"},
			Tier:       "notify", MaxMessages: 3,
			// The first message is the claim's stuck deletion, held by
			// the deletion grace from when the deletion began.
			DeletionHeld: true,
			Tail:         duration(5 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			claim := storageBoundClaim(c, "shop", "data", "fast", "20Gi",
				"pv-data")
			c.list(scheduleClass(c, "fast", "Immediate"),
				storageVolume(c, claim, "pv-data"), claim)
			w := c.deployment("shop", "api", "registry.example.com/api:1", 1)
			storageMount(w, claim.Name)
			c.list(w.objects())
			c.list(w.pod(0, "n1"))
			c.after(time.Minute)
			gone := claim.DeepCopy()
			stamp := metav1.NewTime(c.now)
			gone.DeletionTimestamp = &stamp
			gone.Finalizers = []string{"kubernetes.io/pvc-protection"}
			c.update(gone)
			c.after(12 * time.Minute)
			storageCrashLoop(c, w, "n1", "panic: runtime error: invalid "+
				"memory address or nil pointer dereference", 6)
		},
	}
}
