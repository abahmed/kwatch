package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// newWorkloadScenarios are workloads that never worked since they were
// deployed, for a reason in their own settings.
func newWorkloadScenarios() []scenario {
	return []scenario{newCallerWrongPort(), oldCallerSameLine(),
		podsAskAnotherDNS(), clientNeverConnects(), newCallerOfStoppedWorkload(),
		noInstanceOf("orders"), noInstanceOf("orders", "stock"),
		noInstanceOfAParkedOne(),
		newWorkloadScaledToZero(),
		volumeRefusesUser(true), volumeRefusesUser(false)}
}

const refusedOrders = "error: Post \"http://orders:5050/\": dial tcp " +
	"10.96.40.7:5050: connect: connection refused"

// newCallerWrongPort: a Deployment is applied with a wrong port for the
// Service it calls. Its pod is Ready and no call ever worked.
func newCallerWrongPort() scenario {
	return scenario{
		expect: expectation{
			Name: "new-workload-calls-refused-pods-ready",
			Description: "A new Deployment calls a Service on a port it " +
				"does not have; its pod is Ready and every call is refused.",
			Root: "deployment/shop/front", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/orders",
				"service/shop/orders", "node//n1", "node//n2"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			front := callerOfOrders(c)
			c.after(10 * time.Minute)
			front.deployment.CreationTimestamp = metav1.NewTime(c.now)
			c.create(front.objects())
			c.create(front.pod(0, "n1", startedNow))
			c.after(20 * time.Second)
			failingWindows(c, deploymentID(front), nil, 8, refusedOrders)
		},
	}
}

// oldCallerSameLine is its look-alike: kwatch starts and finds a workload
// that has run for weeks and always logged this line.
func oldCallerSameLine() scenario {
	return scenario{
		expect: expectation{
			Name: "old-workload-always-logged-refused-calls",
			Description: "A workload that has run for weeks logs refused " +
				"calls in every window since kwatch started.",
			Quiet: true, MaxMessages: 0,
			MustNotBlame: []string{"deployment/shop/front",
				"deployment/shop/orders", "service/shop/orders"},
		},
		build: func(c *cluster) {
			front := callerOfOrders(c)
			c.list(front.objects())
			c.list(front.pod(0, "n1"))
			c.after(20 * time.Second)
			failingWindows(c, deploymentID(front), nil, 8, refusedOrders)
		},
	}
}

func callerOfOrders(c *cluster) *workload {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
	orders := c.deployment("shop", "orders",
		"registry.example.com/orders:3", 1)
	c.list(orders.objects())
	pod := orders.pod(0, "n2")
	c.list(pod, clusterService(c, "shop", "orders", 8080),
		trafficSlice(c, "orders", pod))
	front := c.deployment("shop", "front", "registry.example.com/front:2", 1)
	configTemplate(front, func(spec *corev1.PodSpec) {
		spec.Containers[0].Env = []corev1.EnvVar{{Name: "ORDERS_ADDR",
			Value: c.n("orders") + ":5050"}}
	})
	return front
}

// podsAskAnotherDNS: a new Deployment sends its lookups to a server outside
// the cluster, which knows no Service.
func podsAskAnotherDNS() scenario {
	return asksAnotherDNS("new-workload-asks-dns-outside-the-cluster",
		"A new Deployment has dnsPolicy None with an outside name server "+
			"and cannot find the Service it needs.",
		func(c *cluster) string {
			return "java.net.UnknownHostException: " + c.n("orders") +
				": Temporary failure in name resolution"
		})
}

// clientNeverConnects is the same fault behind a client that only says it
// is not connected.
func clientNeverConnects() scenario {
	return asksAnotherDNS("new-workload-outside-dns-client-not-connected",
		"A new Deployment has dnsPolicy None with an outside name server; "+
			"its client names nothing it failed to find.",
		func(*cluster) string {
			return "NacosException: Client not connected, " +
				"current status:STARTING"
		})
}

func asksAnotherDNS(
	name, description string, line func(*cluster) string,
) scenario {
	return scenario{
		expect: expectation{
			Name: name, Description: description,
			Root: "deployment/shop/front", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"cluster-dns//cluster-dns",
				"service/shop/orders", "node//n1", "node//n2"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			front := callerOfOrders(c)
			configTemplate(front, func(spec *corev1.PodSpec) {
				spec.DNSPolicy = corev1.DNSNone
				spec.DNSConfig = &corev1.PodDNSConfig{
					Nameservers: []string{"10.255.5.254"}}
			})
			c.after(10 * time.Minute)
			front.setReady(0)
			front.deployment.CreationTimestamp = metav1.NewTime(c.now)
			c.create(front.objects())
			created := c.now
			for restarts := range int32(4) {
				pod := front.pod(0, "n1", createdAt(created),
					crashLoop(1, "Error", "", restarts+1))
				if restarts == 0 {
					c.create(pod)
				} else {
					c.update(pod)
				}
				c.emit(kube.CrashLogObservation(kube.ContainerID(
					pod.Namespace, pod.Name, "app"), c.now,
					[]string{line(c)}))
				c.warn(c.warningEvent(pod, "Pod", "Unhealthy",
					"Startup probe failed: Get \"http://10.0.1.9:8080/"+
						"ready\": dial tcp 10.0.1.9:8080: connect: "+
						"connection refused", "kubelet", restarts+1))
				c.after(time.Minute)
			}
		},
	}
}

// newCallerOfStoppedWorkload: the workload behind the called Service was
// applied with zero replicas and never ran.
func newCallerOfStoppedWorkload() scenario {
	return scenario{
		expect: expectation{
			Name: "new-workload-calls-service-applied-at-zero-replicas",
			Description: "A Service's Deployment is applied with zero " +
				"replicas; a new caller is Ready and every call to it is " +
				"refused.",
			Root: "deployment/shop/orders", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(10 * time.Minute)
			orders := c.deployment("shop", "orders",
				"registry.example.com/orders:3", 0)
			front := c.deployment("shop", "front",
				"registry.example.com/front:2", 1)
			configTemplate(front, func(spec *corev1.PodSpec) {
				spec.Containers[0].Env = []corev1.EnvVar{{
					Name: "ORDERS_ADDR", Value: c.n("orders") + ":5050"}}
			})
			for _, w := range []*workload{orders, front} {
				w.deployment.CreationTimestamp = metav1.NewTime(c.now)
				c.create(w.objects())
			}
			c.create(clusterService(c, "shop", "orders", 5050),
				trafficSlice(c, "orders"), front.pod(0, "n1", startedNow))
			c.after(20 * time.Second)
			failingWindows(c, deploymentID(front), nil, 8, refusedOrders)
		},
	}
}

// newWorkloadScaledToZero: the called workload is minutes old when
// someone scales it to zero. The scale stopped it, not its creation.
func newWorkloadScaledToZero() scenario {
	return scenario{
		expect: expectation{
			Name: "new-workload-scaled-to-zero-while-called",
			Description: "A Deployment created minutes ago is scaled to " +
				"zero replicas and its Ready caller logs refused calls.",
			Root: "deployment/shop/orders", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			front := c.deployment("shop", "front",
				"registry.example.com/front:2", 1)
			c.list(front.objects())
			c.list(front.pod(0, "n1", startedNow))
			c.after(10 * time.Minute)
			orders := c.deployment("shop", "orders",
				"registry.example.com/orders:3", 1)
			orders.deployment.CreationTimestamp = metav1.NewTime(c.now)
			pod := orders.pod(0, "n1", startedNow)
			c.create(orders.objects())
			c.create(pod, clusterService(c, "shop", "orders", 5050),
				trafficSlice(c, "orders", pod))
			var sampled [][]string
			for range 3 {
				sampled = append(sampled, []string{"info: order placed"})
				c.emit(kube.LogSampleObservation(deploymentID(front), c.now,
					sampled))
				c.after(2 * time.Minute)
			}
			zero := int32(0)
			scaled := orders.deployment.DeepCopy()
			scaled.Spec.Replicas = &zero
			scaled.Status.Replicas, scaled.Status.ReadyReplicas = 0, 0
			scaled.Status.AvailableReplicas = 0
			c.update(scaled)
			c.remove(pod)
			c.update(trafficSlice(c, "orders"))
			c.after(20 * time.Second)
			failingWindows(c, deploymentID(front), sampled, 8,
				refusedOrders)
		},
	}
}

// volumeRefusesUser: a program is denied a file: on its volume, which its
// user may not write to, or, the look-alike, in its own image.
func volumeRefusesUser(onVolume bool) scenario {
	name, path := "volume-files-denied-to-its-user", "/data/lock"
	if !onVolume {
		name, path = "image-files-denied-to-its-user", "/etc/app/lock"
	}
	return scenario{
		expect: expectation{
			Name: name,
			Description: "A new database with a volume at /data crashes: " +
				"it is denied the file " + path + ".",
			Root: "deployment/shop/db", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1",
				"persistentvolumeclaim/shop/data"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(10 * time.Minute)
			db := c.deployment("shop", "db", "registry.example.com/db:7", 1)
			configTemplate(db, func(spec *corev1.PodSpec) {
				user := int64(999)
				spec.SecurityContext = &corev1.PodSecurityContext{
					RunAsUser: &user}
				spec.Volumes = []corev1.Volume{{Name: "data",
					VolumeSource: claimSource(c.n("data"))}}
				spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{
					Name: "data", MountPath: "/data"}}
			})
			db.setReady(0)
			db.deployment.CreationTimestamp = metav1.NewTime(c.now)
			c.create(db.objects())
			claim := storageBoundClaim(c, "shop", "data", "standard",
				"10Gi", "pv-data")
			c.create(scheduleClass(c, "standard", "Immediate"), claim,
				storageVolume(c, claim, "pv-data"))
			crashEachMinute(c, db, "fatal: open "+path+": permission denied")
		},
	}
}

// crashEachMinute starts a pod of w that crashes four times with line.
func crashEachMinute(c *cluster, w *workload, line string) {
	created := c.now
	for restarts := range int32(4) {
		pod := w.pod(0, "n1", createdAt(created),
			crashLoop(1, "Error", "", restarts+1))
		if restarts == 0 {
			c.create(pod)
		} else {
			c.update(pod)
		}
		c.emit(kube.CrashLogObservation(kube.ContainerID(pod.Namespace,
			pod.Name, "app"), c.now, []string{line}))
		c.after(time.Minute)
	}
}

// claimSource is a volume filled by the named claim.
func claimSource(name string) corev1.VolumeSource {
	return corev1.VolumeSource{
		PersistentVolumeClaim: &corev1.
			PersistentVolumeClaimVolumeSource{ClaimName: name}}
}
