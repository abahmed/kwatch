package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// wrongAddressScenarios are faults that leave no error in any log: an
// address in a pod's settings that cannot work, and a volume claim that
// was refused when it was created.
func wrongAddressScenarios() []scenario {
	return []scenario{
		wrongAddress("setting-names-a-port-the-service-lacks",
			"checkout is deployed with a wrong port for Service catalog "+
				"and logs nothing about it.", false,
			func(c *cluster) string { return c.n("catalog") + ":3551" }),
		wrongAddress("setting-names-no-service-another-workload-does",
			"checkout is deployed with a misspelt Service name that the "+
				"same setting of web spells right, and logs nothing.", false,
			func(c *cluster) string { return c.n("catalog") + "ue:3550" }),
		wrongAddress("setting-names-the-right-service",
			"checkout is deployed with the address web uses.", true,
			func(c *cluster) string { return c.n("catalog") + ":3550" }),
		serviceMissesItsNamesake(),
		claimUnderStorageQuota(),
	}
}

func wrongAddress(
	name, description string, quiet bool, address func(*cluster) string,
) scenario {
	expect := expectation{Name: name, Description: description,
		Quiet: quiet, Tail: duration(10 * time.Minute)}
	if !quiet {
		expect.Root, expect.Tier = "deployment/shop/checkout", "notify"
		expect.MaxMessages = 1
		expect.MustNotBlame = []string{"deployment/shop/catalog",
			"service/shop/catalog", "node//n1"}
	}
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"))
		caller := func(name, value string) *workload {
			w := c.deployment("shop", name,
				"registry.example.com/"+name+":1", 1)
			configTemplate(w, func(spec *corev1.PodSpec) {
				spec.Containers[0].Env = []corev1.EnvVar{
					{Name: "CATALOG_ADDR", Value: value},
					// No Service has ever had this name: the program
					// does not use it.
					{Name: "ASSISTANT_ADDR", Value: "assistant:80"}}
			})
			return w
		}
		catalog := c.deployment("shop", "catalog",
			"registry.example.com/catalog:1", 1)
		web := caller("web", c.n("catalog")+":3550")
		backend := catalog.pod(0, "n1", running)
		c.list(catalog.objects())
		c.list(web.objects())
		c.list(backend, clusterService(c, "shop", "catalog", 3550),
			trafficSlice(c, "catalog", backend),
			web.pod(0, "n1", running))
		c.after(10 * time.Minute)
		checkout := caller("checkout", address(c))
		c.create(checkout.objects())
		c.create(checkout.pod(0, "n1", startedNow))
		c.after(10 * time.Minute)
	}}
}

// serviceMissesItsNamesake: nothing is known to call the Service, but it
// carries the name of a running workload and selects another label value.
func serviceMissesItsNamesake() scenario {
	return scenario{
		expect: expectation{Name: "service-misses-its-namesake",
			Description: "Service api selects a misspelt label value " +
				"while Deployment api runs; no caller is known.",
			Root: "service/shop/api", Tier: "notify", MaxMessages: 1,
			MustNotBlame: []string{"deployment/shop/api"},
			Tail:         duration(30 * time.Minute)},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w := c.deployment("shop", "api",
				"registry.example.com/api:1.0", 1)
			c.list(w.objects())
			c.list(w.pod(0, "n1", running))
			c.after(time.Hour)
			svc := clusterService(c, "shop", "api", 8080)
			svc.Spec.Selector = map[string]string{"app": c.n("ap_i")}
			c.create(svc, clusterSlice(c, "shop", "api"))
			c.after(5 * time.Minute)
		},
	}
}

// claimUnderStorageQuota: a release mounts a claim that was refused by the
// namespace's storage quota when it was applied: there is no claim, no
// event about it, and only the quota's limit to read.
func claimUnderStorageQuota() scenario {
	return g2Release(g2Exp("claim-refused-by-storage-quota",
		"A release mounts a claim that the storage quota refused when it "+
			"was applied; the claim does not exist.",
		"persistentvolumeclaim/shop/data-0", "notify", "node//n1",
		"node//n2"),
		func(c *cluster, spec *corev1.PodSpec) {
			spec.Volumes = []corev1.Volume{{Name: "data",
				VolumeSource: corev1.VolumeSource{
					PersistentVolumeClaim: &corev1.
						PersistentVolumeClaimVolumeSource{
						ClaimName: c.n("data-0")}}}}
			c.list(gap3Quota(c, "shop", "storage-quota",
				corev1.ResourceList{corev1.ResourceRequestsStorage: resource.
					MustParse("4Gi")},
				corev1.ResourceList{corev1.ResourceRequestsStorage: resource.
					MustParse("3Gi")}))
		},
		func(c *cluster, w *workload) {
			g2Pending("0/2 nodes are available: persistentvolumeclaim \""+
				c.n("data-0")+"\" not found. preemption: 0/2 nodes are "+
				"available: 2 Preemption is not helpful for scheduling.")(
				c, w)
		})
}
