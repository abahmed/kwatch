package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// stuckReleaseScenarios are releases whose new pods never start while
// both pods of the previous version keep serving the Service.
func stuckReleaseScenarios() []scenario {
	return []scenario{stuckMissingTag(), stuckMissingSecret(),
		stuckSidecarMemory(), stuckProxyDirective(), stuckCPURequest(),
		stuckUnknownHost()}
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
		rs := w.rollout(func(spec *corev1.PodSpec) { edit(c, spec) })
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
