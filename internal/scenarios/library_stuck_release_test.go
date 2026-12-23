package scenarios

import (
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// stuckReleaseScenarios are releases whose new pods never start while
// both pods of the previous version keep serving the Service.
func stuckReleaseScenarios() []scenario {
	return []scenario{stuckMissingTag(), stuckMissingSecret(),
		stuckSidecarMemory(), stuckProxyDirective(), stuckCPURequest(),
		stuckUnknownHost(), stuckRestartBadConfig(), stuckRestartLeak(),
		restartMeetsDeadDependency(),
		stuckOwnDNSConfig(), stuckInitWait()}
}

func stuckExpect(name, description, root string) expectation {
	return expectation{Name: name, Description: description, Root: root,
		Tier: "notify", MaxMessages: 3,
		MustNotBlame: []string{"node//n1", "node//n2"},
		Tail:         duration(12 * time.Minute)}
}

// stuckRelease rolls edit out over a healthy two-replica Deployment
// behind a Service; the one new pod is in state for twelve rounds.
func stuckRelease(
	expect expectation, before, edit func(*cluster, *corev1.PodSpec),
	state func(restarts int32) podState,
) scenario {
	return stuckReleaseWith(expect, before, func(c *cluster, w *workload) {
		edit(c, &w.deployment.Spec.Template.Spec)
	}, state)
}

// stuckReleaseWith is stuckRelease with an edit of the whole workload.
func stuckReleaseWith(
	expect expectation, before func(*cluster, *corev1.PodSpec),
	edit func(*cluster, *workload), state func(restarts int32) podState,
	logs ...func(c *cluster, w *workload, pod *corev1.Pod, restarts int32),
) scenario {
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
		w := c.deployment("shop", "web", "registry.example.com/web:1.27", 2)
		if before != nil {
			configTemplate(w, func(spec *corev1.PodSpec) { before(c, spec) })
		}
		c.list(w.objects())
		old := []*corev1.Pod{w.pod(0, "n1"), w.pod(1, "n2")}
		c.list(old[0], old[1], clusterService(c, "shop", "web", 8080),
			trafficSlice(c, "web", old...))
		c.after(10 * time.Minute)
		w.deployment = w.deployment.DeepCopy()
		edit(c, w)
		rs := w.rollout(func(*corev1.PodSpec) {})
		w.deployment.Status.Replicas = 3
		w.deployment.Status.UpdatedReplicas = 1
		w.deployment.Status.UnavailableReplicas = 1
		c.update(w.deployment)
		c.create(rs)
		c.create(w.pod(0, "n1", startedNow, notReady))
		for restarts := int32(1); restarts <= 12; restarts++ {
			c.after(20 * time.Second)
			pod := w.pod(0, "n1", startedNow, state(restarts))
			c.update(pod)
			c.update(trafficSlice(c, "web", append(old, pod)...))
			for _, emit := range logs {
				emit(c, w, pod, restarts)
			}
			c.after(40 * time.Second)
		}
	}}
}

func stuckMissingTag() scenario {
	const said = "rpc error: code = NotFound desc = failed to pull and " +
		"unpack image \"registry.example.com/web:1.27-alpne\": failed to " +
		"resolve reference \"registry.example.com/web:1.27-alpne\": " +
		"registry.example.com/web:1.27-alpne: not found"
	return stuckRelease(stuckExpect("stuck-release-missing-tag",
		"A release names an image tag that does not exist; the previous "+
			"version keeps serving.", "deployment/shop/web"), nil,
		func(_ *cluster, spec *corev1.PodSpec) {
			spec.Containers[0].Image = "registry.example.com/web:1.27-alpne"
		}, func(int32) podState {
			return gapPending(waiting("ErrImagePull", said))
		})
}

func stuckMissingSecret() scenario {
	return stuckRelease(stuckExpect("stuck-release-missing-secret",
		"A release reads a variable from a Secret nobody created; the "+
			"previous version keeps serving.", "secret/shop/web-secrets"), nil,
		func(c *cluster, spec *corev1.PodSpec) {
			spec.Containers[0].Env = append(spec.Containers[0].Env,
				corev1.EnvVar{Name: "DB_PASSWORD",
					ValueFrom: &corev1.EnvVarSource{
						SecretKeyRef: &corev1.SecretKeySelector{
							LocalObjectReference: corev1.LocalObjectReference{
								Name: c.n("web-secrets")},
							Key: "db-password"}}})
		}, func(int32) podState {
			return gapPending(waiting("CreateContainerConfigError",
				"secret \"web-secrets\" not found"))
		})
}

func stuckSidecarMemory() scenario {
	return stuckRelease(stuckExpect("stuck-release-sidecar-oom",
		"A release adds a log shipper with a 16Mi memory limit that is "+
			"OOMKilled at once; the app container is healthy.",
		"deployment/shop/web"), nil,
		func(_ *cluster, spec *corev1.PodSpec) {
			spec.Containers = append(spec.Containers, corev1.Container{
				Name: "log-shipper", Image: "registry.example.com/shipper:3",
				Resources: corev1.ResourceRequirements{
					Limits: corev1.ResourceList{corev1.ResourceMemory: resource.
						MustParse("16Mi")}}})
		}, func(restarts int32) podState {
			return func(c *cluster, pod *corev1.Pod) {
				notReady(c, pod)
				app := pod.Status.ContainerStatuses[0]
				crashLoop(137, "OOMKilled", "", restarts)(c, pod)
				shipper := pod.Status.ContainerStatuses[0]
				shipper.Name = "log-shipper"
				shipper.Image = "registry.example.com/shipper:3"
				app.Ready = true
				pod.Status.ContainerStatuses = []corev1.ContainerStatus{
					app, shipper}
			}
		})
}

func stuckProxyDirective() scenario {
	return stuckRelease(stuckExpect("stuck-release-unknown-directive",
		"The proxy's new pods refuse a mistyped directive in their "+
			"configuration; the previous pods keep serving.",
		"deployment/shop/web"), nil,
		func(_ *cluster, spec *corev1.PodSpec) {
			spec.Containers[0].Env = append(spec.Containers[0].Env,
				corev1.EnvVar{Name: "RELOADED", Value: "1"})
		}, func(restarts int32) podState {
			return crashLoop(1, "Error", "2026/12/22 22:30:21 [emerg] 1#1: "+
				"unknown directive \"proxy_conect_timeout\" in "+
				"/etc/nginx/conf.d/default.conf:9", restarts)
		})
}

func stuckCPURequest() scenario {
	return stuckRelease(stuckExpect("stuck-release-cpu-request-too-big",
		"A release asks for 64 CPUs, more than any node has; the new pod "+
			"stays Pending.", "deployment/shop/web"), nil,
		func(_ *cluster, spec *corev1.PodSpec) {
			spec.Containers[0].Resources.Requests = corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse("64")}
		}, func(int32) podState {
			return pendingUnscheduled("0/2 nodes are available: 2 Insufficient " +
				"cpu. preemption: 0/2 nodes are available: 2 No preemption " +
				"victims found for incoming pod.")
		})
}

func stuckUnknownHost() scenario {
	host := func(name string) func(*cluster, *corev1.PodSpec) {
		return func(c *cluster, spec *corev1.PodSpec) {
			spec.Containers[0].Env = []corev1.EnvVar{
				{Name: "REDIS_HOST", Value: c.n(name)}}
		}
	}
	withRedis := func(c *cluster, spec *corev1.PodSpec) {
		c.list(clusterService(c, "shop", "redis", 6379))
		host("redis")(c, spec)
	}
	return stuckRelease(stuckExpect("stuck-release-unknown-host",
		"A release points REDIS_HOST at a Service that does not exist; "+
			"the program logs only that the lookup should be tried again.",
		"deployment/shop/web"), withRedis, host("redis-master"),
		func(restarts int32) podState {
			return crashLoop(1, "Error", "redis connection failed (attempt "+
				"1/5): [Errno -3] Try again", restarts)
		})
}

// mountConfig mounts a ConfigMap as a plain volume, which the program
// reads when it starts.
func mountConfig(name string) func(*cluster, *corev1.PodSpec) {
	return func(c *cluster, spec *corev1.PodSpec) {
		cm := configMap(c, "shop", name, map[string]string{"main": "good"})
		c.list(cm)
		spec.Volumes = append(spec.Volumes, corev1.Volume{Name: "conf",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: cm.Name}}}})
	}
}

// restartAfterEdit edits the ConfigMap and restarts the Deployment as
// kubectl rollout restart does.
func restartAfterEdit(name string) func(*cluster, *workload) {
	return func(c *cluster, w *workload) {
		c.update(configMap(c, "shop", name,
			map[string]string{"main": "edited"}))
		c.after(time.Second)
		w.deployment.Spec.Template.Annotations = map[string]string{
			"kubectl.kubernetes.io/restartedAt": c.now.Format(time.RFC3339)}
	}
}

func stuckRestartBadConfig() scenario {
	expect := stuckExpect("restart-loads-bad-config",
		"A mounted proxy configuration is edited with a mistyped "+
			"directive and the Deployment restarted: the new pod refuses "+
			"it, the previous pods keep serving.", "configmap/shop/web-conf")
	expect.MustNotBlame = append(expect.MustNotBlame, "deployment/shop/web")
	return stuckReleaseWith(expect, mountConfig("web-conf"),
		restartAfterEdit("web-conf"), func(restarts int32) podState {
			return crashLoop(1, "Error", "", restarts)
		}, func(c *cluster, _ *workload, pod *corev1.Pod, _ int32) {
			// nginx writes its reason to the log only.
			c.emit(kube.CrashLogObservation(
				kube.ContainerID(pod.Namespace, pod.Name, "app"), c.now,
				[]string{"/docker-entrypoint.sh: Configuration complete; " +
					"ready for start up",
					"2026/12/22 22:30:21 [emerg] 1#1: unknown directive " +
						"\"proxy_conect_timeout\" in " +
						"/etc/nginx/conf.d/default.conf:9"}))
		})
}

func stuckRestartLeak() scenario {
	expect := stuckExpect("restart-loads-leaking-code",
		"A script kept in a ConfigMap is edited and the Deployment "+
			"restarted: its new pod grows until the memory limit kills "+
			"it, again and again.", "configmap/shop/web-code")
	expect.MustNotBlame = append(expect.MustNotBlame, "deployment/shop/web")
	return stuckReleaseWith(expect, func(c *cluster, spec *corev1.PodSpec) {
		mountConfig("web-code")(c, spec)
		spec.Containers[0].Resources.Limits = corev1.ResourceList{
			corev1.ResourceMemory: resource.MustParse("192Mi")}
	}, restartAfterEdit("web-code"), func(restarts int32) podState {
		return crashLoop(137, "OOMKilled", "", restarts)
	})
}

func stuckOwnDNSConfig() scenario {
	const redis = "redis"
	return stuckRelease(stuckExpect("stuck-release-own-dns-config",
		"A release sets its own resolver settings, with the search "+
			"domains of another cluster: short Service names stop "+
			"resolving in its pods only.", "deployment/shop/web"),
		func(c *cluster, spec *corev1.PodSpec) {
			c.list(clusterService(c, "shop", redis, 6379))
			spec.Containers[0].Env = []corev1.EnvVar{
				{Name: "REDIS_HOST", Value: c.n(redis)}}
		}, func(_ *cluster, spec *corev1.PodSpec) {
			spec.DNSPolicy = corev1.DNSNone
			spec.DNSConfig = &corev1.PodDNSConfig{
				Nameservers: []string{"10.96.0.10"},
				Searches: strings.Fields("shop.svc.cluster.internal " +
					"svc.cluster.internal cluster.internal")}
		}, func(restarts int32) podState {
			return crashLoop(1, "Error", "redis connection failed (attempt "+
				"1/5): [Errno -2] Name does not resolve", restarts)
		})
}

func stuckInitWait() scenario {
	var started metav1.Time
	return stuckRelease(stuckExpect("stuck-release-init-waits-missing-service",
		"A release adds an init container that waits for a Service "+
			"nobody created.", "deployment/shop/web"), nil,
		func(c *cluster, spec *corev1.PodSpec) {
			started = metav1.NewTime(c.now)
			spec.InitContainers = []corev1.Container{{Name: "wait-for-db",
				Image: "registry.example.com/busybox:1.37",
				Command: []string{"sh", "-c", "until nc -z " +
					c.n("postgres") + " 5432; do echo waiting for " +
					c.n("postgres") + ":5432; sleep 2; done"}}}
		}, func(int32) podState { return initRunning(started.Time) })
}

// callsRedis configures the web pods to call the Service redis.
func callsRedis(c *cluster, spec *corev1.PodSpec) {
	spec.Containers[0].Env = []corev1.EnvVar{
		{Name: "REDIS_HOST", Value: c.n("redis")}}
}

// restartMeetsDeadDependency: redis moves to a claim whose StorageClass
// does not exist and never starts again; the web Deployment is restarted
// at the same time and its new pod gives up connecting to redis.
func restartMeetsDeadDependency() scenario {
	expect := stuckExpect("restart-meets-dependency-without-volume",
		"A cache is moved to a claim of a StorageClass that does not "+
			"exist, and its caller is restarted: the caller crashes for "+
			"want of the cache, not because of the restart.",
		"storageclass//fast-ssd")
	expect.MustNotBlame = append(expect.MustNotBlame, "deployment/shop/web")
	const refused = "redis connection failed (attempt 1/5): [Errno 111] " +
		"Connection refused"
	return stuckReleaseWith(expect,
		func(c *cluster, spec *corev1.PodSpec) {
			callsRedis(c, spec)
			redis := c.deployment("shop", "redis", "registry.example.com/"+
				"redis:7", 1)
			c.list(redis.objects())
			c.list(scheduleClass(c, "standard",
				storagev1.VolumeBindingImmediate))
			c.list(redis.pod(0, "n1"),
				clusterService(c, "shop", "redis", 6379),
				trafficSlice(c, "redis", redis.pod(0, "n1")))
		},
		func(c *cluster, w *workload) {
			redis := c.deployment("shop", "redis", "registry.example.com/"+
				"redis:7", 1)
			c.remove(redis.pod(0, "n1"))
			claim := scheduleClaim(c, "shop", "redis-data", "fast-ssd")
			c.create(claim)
			c.warn(c.warningEvent(claim, "PersistentVolumeClaim",
				"ProvisioningFailed", "storageclass.storage.k8s.io \""+
					c.n("fast-ssd")+"\" not found",
				"persistentvolume-controller", 3))
			storageMount(redis, claim.Name)
			redis.setReady(0)
			c.update(redis.objects())
			c.create(redis.pod(1, "", pendingUnscheduled("0/2 nodes are "+
				"available: pod has unbound immediate "+
				"PersistentVolumeClaims.")))
			c.update(trafficSlice(c, "redis"))
			c.after(time.Second)
			w.deployment.Spec.Template.Annotations = map[string]string{
				"kubectl.kubernetes.io/restartedAt": c.now.Format(
					time.RFC3339)}
		}, func(restarts int32) podState {
			return crashLoop(1, "Error", refused, restarts)
		}, func(c *cluster, w *workload, _ *corev1.Pod, restarts int32) {
			// The pods that still run answer with errors, not crashes.
			const line = "request failed: redis error: [Errno 111] " +
				"Connection refused"
			sampled := [][]string{{"info: ready"}, {"info: ready"}}
			for range restarts {
				sampled = append(sampled, []string{"info: request received",
					line, line, line, line, line})
			}
			c.emit(kube.LogSampleObservation(inventory.CoreID(
				kube.KindDeployment, "shop", w.deployment.Name), c.now, sampled))
		})
}
