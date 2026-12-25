package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// webCompletedPod is a standalone Job pod that ran to a clean exit and
// still occupies the node. It models an IP held by a Completed pod.
func webCompletedPod(c *cluster, ns, name string, i int) *corev1.Pod {
	n := c.n(name) + "-" + itoa(i)
	now := metav1.NewTime(c.now)
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: n, Namespace: c.n(ns), UID: types.UID(n),
			CreationTimestamp: now,
		},
		Spec: corev1.PodSpec{NodeName: c.n("n1"),
			Containers: []corev1.Container{{Name: "app",
				Image: "registry.example.com/" + name + ":1"}}},
		Status: corev1.PodStatus{Phase: corev1.PodSucceeded,
			ContainerStatuses: []corev1.ContainerStatus{{Name: "app",
				State: corev1.ContainerState{Terminated: &corev1.
					ContainerStateTerminated{ExitCode: 0,
					Reason: "Completed"}}}}},
	}
}

// webBScenarios are scenarios written from public incident write-ups in
// SCENARIO_GAPS_25.md: CNI IP exhaustion, storage mounts and node faults.
func webBScenarios() []scenario {
	return []scenario{
		webCNIIPRangeExhausted(), webIPHeldByCompletedPods(),
		webEphemeralStorageEvictsHog(), webMountDeadlineIsDNS(),
		webStaleNFSMountOnNode(), webReadinessCoupledDependency(),
	}
}

// webCNIIPRangeExhausted: a node's pod CIDR has no free addresses, so new
// pods scheduled there cannot get a sandbox. Two Deployments' new replicas
// on n1 both fail the same way; the node's IPAM range is the cause.
func webCNIIPRangeExhausted() scenario {
	const message = "failed to create pod sandbox: rpc error: code = " +
		"Unknown desc = failed to setup network for sandbox: plugin " +
		"type=\"host-local\" failed (add): failed to allocate for range " +
		"0: no IP addresses available in range set: 10.244.1.1-10.244.1.254"
	return scenario{
		expect: g2Exp("web-cni-ip-range-exhausted-on-node",
			"A node's pod CIDR is exhausted; new pods of two Deployments "+
				"on it stay ContainerCreating with FailedCreatePodSandBox "+
				"\"no IP addresses available in range set\".",
			"node//n1", "notify", "deployment/shop/api",
			"deployment/shop/worker").budget(1).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			api := c.deployment("shop", "api",
				"registry.example.com/api:3", 2)
			worker := c.deployment("shop", "worker",
				"registry.example.com/worker:3", 2)
			for _, w := range []*workload{api, worker} {
				c.list(w.objects())
				c.list(w.pod(0, "n2"))
			}
			c.after(time.Minute)
			created := c.now
			for round := int32(1); round <= 6; round++ {
				for _, w := range []*workload{api, worker} {
					pod := w.pod(1, "n1", createdAt(created),
						gapPending(waiting("ContainerCreating", "")))
					c.update(pod)
					gapKubelet(c, pod, "FailedCreatePodSandBox", message,
						round)
				}
				c.after(time.Minute)
			}
		},
	}
}

// webIPHeldByCompletedPods: the node's range is full because Completed Job
// pods never released their IPs, though little actually runs. A new
// Deployment pod on n1 cannot get a sandbox. The node leak is the cause,
// not the Deployment or its image.
func webIPHeldByCompletedPods() scenario {
	const message = "failed to create pod sandbox: rpc error: code = " +
		"Unknown desc = failed to setup network for sandbox: failed to " +
		"allocate for range 0: no IP addresses available in range set"
	return scenario{
		expect: g2Exp("web-ip-exhausted-by-completed-job-pods",
			"Completed Job pods never released their IPs and fill the "+
				"node range; a new Deployment pod cannot get a sandbox.",
			"node//n1", "notify", "deployment/shop/reports").
			budget(2).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			for i := range 8 {
				c.list(webCompletedPod(c, "batch", "import", i))
			}
			w := c.deployment("shop", "reports",
				"registry.example.com/reports:2", 1)
			c.list(w.objects())
			c.after(time.Minute)
			w.setReady(0)
			c.update(w.objects())
			created := c.now
			for round := int32(1); round <= 6; round++ {
				pod := w.pod(0, "n1", createdAt(created),
					gapPending(waiting("ContainerCreating", "")))
				c.update(pod)
				gapKubelet(c, pod, "FailedCreatePodSandBox", message, round)
				c.after(time.Minute)
			}
		},
	}
}

// webEphemeralStorageEvictsHog: one workload writes to an emptyDir until
// the kubelet evicts it for exceeding ephemeral-storage, while peer
// workloads on the node keep running. The consumer is the cause, not the
// node as a whole.
func webEphemeralStorageEvictsHog() scenario {
	const message = "The node was low on resource: ephemeral-storage. " +
		"Container exporter was using 14Gi, request is 0, has larger " +
		"consumption of ephemeral-storage."
	return scenario{
		expect: g2Exp("web-ephemeral-storage-evicts-the-consumer",
			"One workload fills an emptyDir and is evicted for exceeding "+
				"ephemeral-storage while peers on the node run on; the "+
				"consumer is the cause.",
			"deployment/shop/exporter", "notify", "node//n1",
			"deployment/shop/web").budget(2).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			exporter := c.deployment("shop", "exporter",
				"registry.example.com/exporter:2", 2)
			web := c.deployment("shop", "web",
				"registry.example.com/web:4", 2)
			c.list(exporter.objects())
			c.list(web.objects())
			c.list(exporter.pod(0, "n1"), exporter.pod(1, "n2"),
				web.pod(0, "n1"), web.pod(1, "n2"))
			c.after(2 * time.Minute)
			for round := int32(1); round <= 5; round++ {
				pod := exporter.pod(0, "n1", evicted(message))
				nodeDisruption(c, pod, "TerminationByKubelet",
					"The node was low on resource: ephemeral-storage.")
				c.update(pod)
				c.warn(c.warningEvent(pod, "Pod", "Evicted", message,
					"kubelet", round))
				exporter.setReady(1)
				c.update(exporter.objects())
				c.after(2 * time.Minute)
			}
		},
	}
}

// webMountDeadlineIsDNS: the CSI node plugin cannot resolve the storage
// backend's hostname because cluster DNS is down, so mounts time out. The
// mount timeout is a symptom; DNS is the cause.
func webMountDeadlineIsDNS() scenario {
	const mount = "MountVolume.SetUp failed for volume \"data\" : rpc " +
		"error: code = DeadlineExceeded desc = context deadline exceeded"
	const dnsErr = "lookup nfs.storage.svc.cluster.local on 10.96.0.10:53" +
		": read udp 10.244.1.7:41234->10.96.0.10:53: i/o timeout"
	return scenario{
		expect: expectation{
			Name: "web-mount-deadline-cause-is-dns",
			Description: "Cluster DNS is down, so the CSI plugin cannot " +
				"resolve the storage backend and mounts time out; the " +
				"mount timeout is only a symptom.",
			Root: "cluster-dns//cluster-dns", Tier: "page", MaxMessages: 2,
			MustNotBlame: []string{
				"persistentvolumeclaim/shop/orders-data",
				"deployment/shop/orders", "node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			dns := c.deployment("kube-system", "coredns",
				"registry.k8s.io/coredns/coredns:v1.11.1", 2)
			orders := c.deployment("shop", "orders",
				"registry.example.com/orders:2", 1)
			c.list(dns.objects())
			c.list(orders.objects())
			c.probe(kube.ClusterDNS, "")
			c.after(time.Minute)
			loop := "[FATAL] plugin/loop: Loop detected for zone \".\""
			dns.setReady(0)
			orders.setReady(0)
			c.update(dns.objects())
			c.update(orders.objects())
			created := c.now
			for round := int32(1); round <= 6; round++ {
				c.update(dns.pod(0, "n1", crashLoop(1, "Error", loop,
					round)))
				c.probe(kube.ClusterDNS, dnsErr)
				pod := orders.pod(0, "n1", createdAt(created),
					gapPending(waiting("ContainerCreating", "")))
				c.update(pod)
				gapKubelet(c, pod, "FailedMount", mount, round)
				c.after(time.Minute)
			}
		},
	}
}

// webStaleNFSMountOnNode: one old node has stale NFS handles; pods there
// get stuck mounting, while the same Deployment's replicas on other nodes
// mount fine. The node is the cause, not the PVC or the Deployment.
func webStaleNFSMountOnNode() scenario {
	const message = "MountVolume.SetUp failed for volume \"data\" : " +
		"mount failed: exit status 32: mount.nfs: Stale file handle"
	return scenario{
		expect: g2Exp("web-stale-nfs-mount-on-one-node",
			"One node has stale NFS handles; pods there stay "+
				"ContainerCreating with a stale-file-handle FailedMount "+
				"while replicas on other nodes mount fine.",
			"node//n1", "notify", "deployment/shop/media",
			"persistentvolumeclaim/shop/media-data").
			budget(2).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "media",
				"registry.example.com/media:3", 2)
			c.list(w.objects())
			c.list(w.pod(0, "n2"))
			c.after(time.Minute)
			created := c.now
			for round := int32(1); round <= 6; round++ {
				pod := w.pod(1, "n1", createdAt(created),
					gapPending(waiting("ContainerCreating", "")))
				c.update(pod)
				gapKubelet(c, pod, "FailedMount", message, round)
				c.after(time.Minute)
			}
		},
	}
}

// webReadinessCoupledDependency: every app pod's readiness probe checks a
// backend; the backend outage makes all pods NotReady, so they drop out of
// the Service. The backend is the cause, not the app.
func webReadinessCoupledDependency() scenario {
	const probe = "Readiness probe failed: HTTP probe failed with " +
		"statuscode: 503"
	const beErr = "panic: cannot bind to :9000: address already in use"
	return scenario{
		expect: g2Exp("web-readiness-coupled-dependency-empties-service",
			"Every app pod's readiness probe checks a backend; the "+
				"backend outage makes all app pods NotReady and empties "+
				"their Service.",
			"deployment/shop/backend", "notify", "deployment/shop/api").
			budget(2).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			backend := c.deployment("shop", "backend",
				"registry.example.com/backend:2", 1)
			api := c.deployment("shop", "api",
				"registry.example.com/api:5", 2)
			c.list(backend.objects())
			c.list(api.objects())
			c.list(backend.pod(0, "n1"), api.pod(0, "n1"), api.pod(1, "n1"))
			c.after(time.Minute)
			for round := int32(1); round <= 6; round++ {
				c.update(backend.pod(0, "n1", crashLoop(2, "Error", beErr,
					round)))
				backend.setReady(0)
				c.update(backend.objects())
				for replica := range 2 {
					pod := api.pod(replica, "n1", notReady)
					c.update(pod)
					gapKubelet(c, pod, "Unhealthy", probe, round)
				}
				api.setReady(0)
				c.update(api.objects())
				c.after(time.Minute)
			}
		},
	}
}
