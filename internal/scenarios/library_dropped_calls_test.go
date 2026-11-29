package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// droppedCallScenarios are releases that stop naming a Service the
// previous revision called: the pods of the new revision no longer
// declare it, which only the workload's template shows.
func droppedCallScenarios() []scenario {
	return []scenario{
		{expect: expectation{
			Name: "rollout-drops-service-dependency",
			Description: "A release removes the environment value that " +
				"names the service-b Service from the API's pod " +
				"template, and the new pods crash.",
			Root: "deployment/shop/api", Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"node//n1",
				"deployment/shop/service-b", "service/shop/service-b"},
		}, build: func(c *cluster) { buildDropsServiceBCall(c, false) }},
		{expect: expectation{
			Name: "rollout-drops-service-dependency-and-back",
			Description: "A release removes the environment value that " +
				"names the service-b Service and the next one, 20 " +
				"seconds later, puts it back; nothing fails.",
			Quiet: true,
		}, build: func(c *cluster) { buildDropsServiceBCall(c, true) }},
	}
}

// withPaxorCall sets or clears the API's SERVICE_B_ADDR.
func withServiceBCall(c *cluster, call bool) func(*corev1.PodSpec) {
	return func(spec *corev1.PodSpec) {
		spec.Containers[0].Env = nil
		if call {
			spec.Containers[0].Env = []corev1.EnvVar{{
				Name: "SERVICE_B_ADDR", Value: c.n("service-b") + ":8080"}}
		}
	}
}

// buildDropsPaxorCall lists the API calling the service-b Service,
// then rolls out a release without that call. With back the next
// release restores it 20 seconds later and every pod is ready;
// otherwise the new pods crash with a missing setting.
func buildDropsServiceBCall(c *cluster, back bool) {
	c.list(c.node("n1", "zone-a"))
	serviceB := c.deployment("shop", "service-b",
		"registry.example.com/service-b:3", 1)
	c.list(serviceB.objects())
	serviceBPod := serviceB.pod(0, "n1")
	c.list(serviceBPod, clusterService(c, "shop", "service-b", 8080),
		trafficSlice(c, "service-b", serviceBPod))
	api := c.deployment("shop", "api", "registry.example.com/api:5", 2)
	configTemplate(api, withServiceBCall(c, true))
	c.list(api.objects())
	c.list(api.pod(0, "n1"), api.pod(1, "n1"))
	c.after(10 * time.Minute)
	rs := api.rollout(withServiceBCall(c, false))
	c.update(api.deployment)
	c.create(rs)
	c.after(20 * time.Second)
	if back {
		api.rollout(withServiceBCall(c, true))
		api.setReady(2)
		c.update(api.objects())
		c.after(10 * time.Minute)
		return
	}
	c.create(api.pod(0, "n1", startedNow, notReady))
	for restarts := int32(1); restarts <= 5; restarts++ {
		c.update(api.pod(0, "n1", startedNow, crashLoop(1, "Error",
			"panic: missing setting SERVICE_B_ADDR", restarts)))
		c.after(45 * time.Second)
	}
}
