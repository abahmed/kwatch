package scenarios

import (
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// releaseSettingScenarios are releases that change one setting to a value
// the cluster or the program cannot live with.
func releaseSettingScenarios() []scenario {
	return []scenario{releaseBatchSizeMemory(), releaseLivenessWrongPort(),
		releaseRefusedByMemoryQuota(), batchSizeAndSelectorEdit()}
}

// batchSize gives the container a memory limit and a batch size.
func batchSize(size string) func(*cluster, *corev1.PodSpec) {
	return func(_ *cluster, spec *corev1.PodSpec) {
		spec.Containers[0].Env = []corev1.EnvVar{
			{Name: "BATCH_SIZE", Value: size}}
		spec.Containers[0].Resources.Limits = corev1.ResourceList{
			corev1.ResourceMemory: resource.MustParse("192Mi")}
	}
}

func releaseBatchSizeMemory() scenario {
	return stuckRelease(stuckExpect("release-batch-size-oom",
		"A release raises BATCH_SIZE from 500 to 2500; the new pod is "+
			"OOMKilled at its unchanged memory limit.",
		"deployment/shop/web"), batchSize("500"), batchSize("2500"),
		func(restarts int32) podState {
			return crashLoop(137, "OOMKilled", "", restarts)
		})
}

// livenessPort probes the container, which listens on 8080, on port.
func livenessPort(port int32) func(*corev1.PodSpec) {
	return func(spec *corev1.PodSpec) {
		spec.Containers[0].Ports = []corev1.ContainerPort{{
			Name: "http", ContainerPort: 8080}}
		spec.Containers[0].LivenessProbe = &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
				Path: "/healthz", Port: intstr.FromInt32(port)}}}
	}
}

func releaseLivenessWrongPort() scenario {
	return scenario{
		expect: stuckExpect("release-liveness-probe-wrong-port",
			"A release points the liveness probe at a port the app does "+
				"not listen on; the kubelet keeps restarting healthy "+
				"containers.", "deployment/shop/api"),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "api", "registry.example.com/api:5", 2)
			configTemplate(w, livenessPort(8080))
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(10 * time.Minute)
			rs := w.rollout(livenessPort(8081))
			c.update(w.deployment)
			c.create(rs)
			c.create(w.pod(0, "n1", startedNow), w.pod(1, "n2", startedNow))
			for restarts := int32(1); restarts <= 10; restarts++ {
				c.after(40 * time.Second)
				for i, node := range []string{"n1", "n2"} {
					pod := w.pod(i, node, killedByLiveness(restarts))
					ev := c.warningEvent(pod, "Pod", "Unhealthy",
						"Liveness probe failed: Get \"http://10.244.0.9:"+
							"8081/healthz\": dial tcp 10.244.0.9:8081: "+
							"connect: connection refused", "kubelet", 3)
					ev.InvolvedObject.FieldPath = "spec.containers{app}"
					c.warn(ev)
					c.update(pod)
				}
			}
		},
	}
}

// memoryQuota is a used-up quota on requested memory.
func memoryQuota(c *cluster) *corev1.ResourceQuota {
	full := corev1.ResourceList{
		corev1.ResourceRequestsMemory: resource.MustParse("200Mi")}
	return &corev1.ResourceQuota{
		ObjectMeta: clusterMeta(c, "shop", "compute-quota", "quota"),
		Spec:       corev1.ResourceQuotaSpec{Hard: full},
		Status:     corev1.ResourceQuotaStatus{Hard: full, Used: full},
	}
}

func releaseRefusedByMemoryQuota() scenario {
	expect := stuckExpect("release-refused-by-memory-quota",
		"A quota on requested memory leaves no room for the extra pod of "+
			"a rolling update; both old pods keep serving.",
		"resourcequota/shop/compute-quota")
	expect.MustNotBlame = append(expect.MustNotBlame, "deployment/shop/web")
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
		w := c.deployment("shop", "web", "registry.example.com/web:1.27", 2)
		c.list(w.objects())
		pods := []*corev1.Pod{w.pod(0, "n1"), w.pod(1, "n2")}
		c.list(pods[0], pods[1], clusterService(c, "shop", "web", 8080),
			trafficSlice(c, "web", pods...))
		c.after(10 * time.Minute)
		c.create(memoryQuota(c))
		c.after(time.Second)
		w.deployment = w.deployment.DeepCopy()
		rs := w.rollout(func(spec *corev1.PodSpec) {
			spec.Containers[0].Env = []corev1.EnvVar{
				{Name: "LOG_LEVEL", Value: "info"}}
		})
		w.deployment.Status.UpdatedReplicas = 0
		c.update(w.deployment)
		c.create(rs)
		for n := int32(1); n <= 6; n++ {
			c.warn(c.warningEvent(rs, "ReplicaSet", "FailedCreate",
				fmt.Sprintf("Error creating: pods \"%s-%c\" is forbidden: "+
					"exceeded quota: %s, requested: requests.memory=32Mi, "+
					"used: requests.memory=200Mi, limited: "+
					"requests.memory=200Mi", rs.Name, 'e'+rune(n),
					c.n("compute-quota")), "replicaset-controller", n*4))
			c.after(time.Minute)
		}
	}}
}

// batchSizeAndSelectorEdit: two changes minutes apart break two unrelated
// things; each is told with its own cause.
func batchSizeAndSelectorEdit() scenario {
	expect := stuckExpect("release-oom-next-to-selector-edit",
		"A release raises BATCH_SIZE and is OOMKilled while the selector "+
			"of another app's Service is edited to match no pod; two "+
			"unrelated failures.", "deployment/shop/web")
	expect.OtherRoots = []string{"service/shop/store"}
	expect.MustNotBlame = append(expect.MustNotBlame, "deployment/shop/store")
	expect.MaxMessages = 4
	release := releaseBatchSizeMemory()
	return scenario{expect: expect, build: func(c *cluster) {
		store := c.deployment("shop", "store",
			"registry.example.com/store:3", 2)
		c.list(store.objects())
		pods := []*corev1.Pod{store.pod(0, "n1"), store.pod(1, "n2")}
		svc := clusterService(c, "shop", "store", 8080)
		c.list(pods[0], pods[1], svc, trafficSlice(c, "store", pods...))
		release.build(c)
		edited := last(c, svc)
		edited.Spec.Selector = map[string]string{
			"app": c.n("store"), "tier": "front"}
		c.update(edited)
		c.update(trafficSlice(c, "store"))
		c.after(5 * time.Minute)
	}}
}
