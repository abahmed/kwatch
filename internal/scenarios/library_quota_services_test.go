package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// quotaServiceScenarios are namespaces whose quota for Services is full.
func quotaServiceScenarios() []scenario {
	return []scenario{serviceRefusedByQuota(), serviceQuotaFullQuiet()}
}

// serviceRefusedByQuota: a release is applied while the quota for
// Services is full. The API server refuses Service billing and tells only
// the client; its Deployment runs and checkout calls a name that does not
// exist.
func serviceRefusedByQuota() scenario {
	return scenario{
		expect: expectation{
			Name: "service-refused-by-full-quota-pods-ready",
			Description: "The namespace's quota for Services is full, so " +
				"Service billing was not created; checkout is configured " +
				"to call it.",
			Root: "resourcequota/shop/service-quota", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/checkout",
				"deployment/shop/billing", "node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			callerUnderServiceQuota(c, false)
			c.after(10 * time.Minute)
		},
	}
}

// serviceQuotaFullQuiet is its look-alike: the quota is as full, and
// every Service that is called exists.
func serviceQuotaFullQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "service-quota-full-every-service-exists",
			Description: "The namespace's quota for Services is full and " +
				"every Service its pods call exists.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			callerUnderServiceQuota(c, true)
			c.after(10 * time.Minute)
		},
	}
}

// callerUnderServiceQuota applies billing, with its Service or without,
// and checkout, which calls it, in a namespace with no Service left.
func callerUnderServiceQuota(c *cluster, served bool) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
	full := corev1.ResourceList{
		corev1.ResourceServices: resource.MustParse("5")}
	c.list(gap3Quota(c, "shop", "service-quota", full, full))
	c.after(5 * time.Minute)
	billing := c.deployment("shop", "billing",
		"registry.example.com/billing:1", 1)
	c.create(billing.objects())
	backend := billing.pod(0, "n1", startedNow)
	c.create(backend)
	if served {
		c.create(clusterService(c, "shop", "billing", 8080))
		c.create(trafficSlice(c, "billing", backend))
	}
	checkout := c.deployment("shop", "checkout",
		"registry.example.com/checkout:1", 1)
	configTemplate(checkout, func(spec *corev1.PodSpec) {
		spec.Containers[0].Env = []corev1.EnvVar{
			{Name: "BILLING_ADDR", Value: c.n("billing") + ":8080"}}
	})
	c.create(checkout.objects())
	c.create(checkout.pod(0, "n2", startedNow))
}
