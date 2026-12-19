package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// negativePolicyScenarios hold look-alikes of a NetworkPolicy that
// blocks a call.
func negativePolicyScenarios() []scenario {
	return []scenario{negPolicyAdditiveAllow(), negPolicyPanicAtStart()}
}

// negPolicyAdditiveAllow: payments carries a policy that admits only
// admin pods, and a second one that admits web. Policies add up, so web
// is allowed; its timeouts are the payments pods crash looping.
func negPolicyAdditiveAllow() scenario {
	return scenario{
		expect: expectation{
			Name: "policy-second-allow-callee-crashing",
			Description: "A callee has an admin-only NetworkPolicy and a " +
				"second one that admits the caller; the caller's " +
				"timeouts come from the callee crash looping.",
			Root: "deployment/shop/payments", Tier: "notify",
			MaxMessages: 2, Tail: duration(10 * time.Minute),
			MustNotBlame: []string{"networkpolicy/shop/payments-ingress",
				"deployment/shop/web", "node//n1"},
		},
		build: buildNegPolicyAdditive,
	}
}

func buildNegPolicyAdditive(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	payments := c.deployment("shop", "payments",
		"registry.example.com/payments:6", 2)
	c.list(payments.objects())
	c.list(payments.pod(0, "n1"), payments.pod(1, "n1"))
	c.list(clusterService(c, "shop", "payments", 8080))
	web := c.deployment("shop", "web", "registry.example.com/web:3", 2)
	configTemplate(web, func(spec *corev1.PodSpec) {
		spec.Containers[0].Env = []corev1.EnvVar{{
			Name: "PAYMENTS_URL", Value: "http://" + c.n("payments") +
				":8080"}}
	})
	c.list(web.objects())
	c.list(web.pod(0, "n1"), web.pod(1, "n1"))
	c.list(adminOnlyIngress(c, payments), webIngress(c, payments))
	id := inventory.CoreID(kube.KindDeployment, "shop", web.deployment.Name)
	var sampled [][]string
	for range 3 {
		sampled = cleanWindow(c, id, sampled)
	}
	line := "error: POST http://" + c.n("payments") + ":8080/charge: " +
		"dial tcp 10.96.22.7:8080: connect: connection refused"
	for restarts := int32(1); restarts <= 6; restarts++ {
		c.update(payments.pod(0, "n1", crashLoop(1, "Error",
			"panic: ledger schema version 41 is newer than 40", restarts)),
			payments.pod(1, "n1", crashLoop(1, "Error",
				"panic: ledger schema version 41 is newer than 40",
				restarts)))
		payments.setReady(0)
		c.update(payments.objects())
		sampled = append(sampled, []string{"info: request received", line})
		c.emit(kube.LogSampleObservation(id, c.now, sampled))
		c.after(2 * time.Minute)
	}
}

// webIngress admits ingress to the workload from pods labelled app=web.
func webIngress(c *cluster, w *workload) *networkingv1.NetworkPolicy {
	policy := adminOnlyIngress(c, w)
	policy.ObjectMeta = clusterMeta(c, "shop", "payments-from-web", "netpol")
	policy.Spec.Ingress[0].From[0].PodSelector = &metav1.LabelSelector{
		MatchLabels: map[string]string{"app": "web"}}
	return policy
}

// negPolicyPanicAtStart: a hardening policy that admits only admin pods
// to payments is applied; a minute later the web pods start crashing on
// a panic in their own config parsing, which names no call. The policy
// would cut web's calls once it ran, but the panic is web's own.
func negPolicyPanicAtStart() scenario {
	return scenario{
		expect: expectation{
			Name: "policy-applied-before-startup-panic",
			Description: "A caller-excluding NetworkPolicy is created a " +
				"minute before the caller crashes on a startup panic " +
				"that names no network call.",
			Root: "deployment/shop/web", Tier: "notify",
			MaxMessages: 2, Tail: duration(10 * time.Minute),
			MustNotBlame: []string{"networkpolicy/shop/payments-ingress",
				"deployment/shop/payments", "node//n1"},
		},
		build: buildNegPolicyPanic,
	}
}

func buildNegPolicyPanic(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	payments := c.deployment("shop", "payments",
		"registry.example.com/payments:6", 2)
	c.list(payments.objects())
	payPods := []*corev1.Pod{payments.pod(0, "n1"), payments.pod(1, "n1")}
	c.list(payPods[0], payPods[1], clusterService(c, "shop", "payments", 8080),
		trafficSlice(c, "payments", payPods...))
	web := c.deployment("shop", "web", "registry.example.com/web:3", 2)
	configTemplate(web, func(spec *corev1.PodSpec) {
		spec.Containers[0].Env = []corev1.EnvVar{{
			Name: "PAYMENTS_URL", Value: "http://" + c.n("payments") +
				":8080"}}
	})
	c.list(web.objects())
	c.list(web.pod(0, "n1"), web.pod(1, "n1"))
	c.after(time.Minute)
	c.create(adminOnlyIngress(c, payments))
	c.after(time.Minute)
	const panicText = "panic: runtime error: index out of range [3] " +
		"with length 3\n\ngoroutine 1 [running]:\nmain.parseFeatureFlags"
	for restarts := int32(1); restarts <= 6; restarts++ {
		c.update(web.pod(0, "n1", crashLoop(2, "Error", panicText, restarts)),
			web.pod(1, "n1", crashLoop(2, "Error", panicText, restarts)))
		web.setReady(0)
		c.update(web.objects())
		c.after(time.Minute)
	}
}
