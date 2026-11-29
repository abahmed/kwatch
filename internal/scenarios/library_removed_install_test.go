package scenarios

import (
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// removedInstallScenarios are whole installs that were removed while
// some of their objects stayed: each install is one incident rooted at
// what was removed, whatever detector found each object, and nothing
// of another install joins it.
func removedInstallScenarios() []scenario {
	return []scenario{
		removedEngineTwoServices(), removedMeshControlPlane(),
		removedOperatorNoWorkload(),
	}
}

// removedEngineTwoServices: a policy engine was uninstalled with its
// namespace. Its release is stuck uninstalling, four expired serving
// certificates stay in the release namespace, and six webhooks call
// its two gone Services: two call the cleanup Service, four the main
// one. Beside it, another operator's webhook Service has no ready
// pods. The engine's leftovers are one incident rooted at its release;
// the operator's webhooks are another, and no engine object joins it.
func removedEngineTwoServices() scenario {
	return scenario{
		expect: expectation{
			Name: "removed-engine-two-services",
			Description: "An uninstalled policy engine left six " +
				"webhooks calling its two gone Services, its release " +
				"stuck uninstalling and four expired certificates, " +
				"beside another operator whose webhook Service has " +
				"no ready pods: two incidents, one per install.",
			Root: "helmrelease/apps/engine",
			OtherRoots: []string{
				"service/apps/telemetry-operator-webhook"},
			Tier: "digest", MaxMessages: 2, Tail: duration(time.Hour),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			listRemovedEngine(c)
			listIdleOperator(c)
			c.after(time.Minute)
		},
	}
}

// listRemovedEngine lists what the removed engine left behind.
func listRemovedEngine(c *cluster) {
	for _, hook := range []struct{ name, service string }{
		{"engine-cleanup-validating", "engine-cleanup-controller"},
		{"engine-ttl-validating", "engine-cleanup-controller"},
		{"engine-exception-validating", "engine-svc"},
		{"engine-global-context-validating", "engine-svc"},
		{"engine-resource-validating", "engine-svc"},
		{"engine-policy-validating", "engine-svc"},
	} {
		config := ignoringHook(clusterValidatingHook(c, hook.name,
			hook.name+".engine.example.com", "engine-system",
			hook.service))
		config.Labels = map[string]string{
			"app.kubernetes.io/instance": c.n("engine")}
		c.list(config)
	}
	for _, name := range []string{
		"engine-cleanup-controller.apps.svc.engine-tls-pair",
		"engine-cleanup-controller.apps.svc.engine-tls-ca",
		"engine-svc.apps.svc.engine-tls-pair",
		"engine-svc.apps.svc.engine-tls-ca",
	} {
		c.list(agedTLSSecret(c, "apps", name, leftAge))
	}
	c.helmReleaseAged("apps", "engine", leftAge, "deployed",
		"uninstalling")
}

// listIdleOperator lists an operator of namespace apps whose webhook
// Service has no ready pods, called by one mutating and one validating
// webhook that ignore failure.
func listIdleOperator(c *cluster) {
	const svc = "telemetry-operator-webhook"
	c.list(clusterService(c, "apps", svc, 443),
		clusterSlice(c, "apps", svc))
	c.list(ignoringMutatingHook(c, "telemetry-operator-mutation",
		"mpod.telemetry.example.com", "apps", svc))
	c.list(ignoringHook(clusterValidatingHook(c,
		"telemetry-operator-validation", "vpod.telemetry.example.com",
		"apps", svc)))
}

// removedMeshControlPlane: a mesh control plane Deployment was removed.
// Its Service stays with no pods, its autoscaler targets the gone
// Deployment, its budget selects nothing, its injector ignores
// failure, and two validating webhooks that fail closed call its
// Service. One incident, rooted at the removed Deployment, at the
// tier of its loudest member.
func removedMeshControlPlane() scenario {
	return scenario{
		expect: expectation{
			Name: "removed-mesh-control-plane",
			Description: "A removed mesh Deployment left its Service " +
				"without pods, an autoscaler and a budget of it, an " +
				"injector that ignores failure and two fail-closed " +
				"validators: one incident at the validators' tier.",
			Root: "deployment/mesh-ctl/meshd",
			Tier: "notify", MaxMessages: 2, Tail: duration(time.Hour),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			listRemovedMesh(c)
			c.after(time.Minute)
		},
	}
}

// listRemovedMesh lists what the removed mesh Deployment left behind.
func listRemovedMesh(c *cluster) {
	c.list(emptyBudget(c, "mesh-ctl", "meshd", "meshd"))
	c.list(missingTargetHPA(c, "mesh-ctl", "meshd", "meshd"))
	c.list(ignoringMutatingHook(c, "mesh-sidecar-injector",
		"sidecar.mesh.example.com", "mesh-ctl", "meshd"))
	listMeshValidators(c)
}

// listMeshValidators lists the mesh Service, without pods, and its two
// validating webhooks that fail closed.
func listMeshValidators(c *cluster) {
	c.list(clusterService(c, "mesh-ctl", "meshd", 443),
		clusterSlice(c, "mesh-ctl", "meshd"))
	for _, name := range []string{"mesh-validator-mesh-ctl",
		"meshd-default-validator"} {
		config := clusterValidatingHook(c, name,
			"validation.mesh.example.com", "mesh-ctl", "meshd")
		config.CreationTimestamp = metav1.NewTime(c.now.Add(-leftAge))
		c.list(config)
	}
}

// removedOperatorNoWorkload: an operator was removed and no workload
// is left in its namespace. Its webhook Service stays without pods,
// called by a webhook that ignores failure, beside its expired serving
// certificate and a budget that selects nothing: one digest incident
// rooted at the Service, the webhook among its members.
func removedOperatorNoWorkload() scenario {
	return scenario{
		expect: expectation{
			Name: "removed-operator-no-workload",
			Description: "A removed operator left its webhook Service " +
				"without pods, its webhook, its expired certificate " +
				"and a budget selecting nothing: one digest incident " +
				"rooted at the Service.",
			Root: "service/elastic-ops/elastic-webhook-server",
			Tier: "digest", MaxMessages: 1, Tail: duration(time.Hour),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			const ns, svc = "elastic-ops", "elastic-webhook-server"
			c.list(clusterService(c, ns, svc, 443),
				clusterSlice(c, ns, svc))
			c.list(ignoringHook(clusterValidatingHook(c,
				"elastic-webhook.k8s.example.com",
				"elastic-webhook.k8s.example.com", ns, svc)))
			c.list(agedTLSSecret(c, ns, svc+"-cert", leftAge))
			c.list(emptyBudget(c, ns, "elastic-operator",
				"elastic-webhook-server"))
			c.after(time.Minute)
		},
	}
}

// listParked lists a Deployment of namespace parked at zero replicas
// weeks ago, its Service and an Ingress that still routes to it.
func listParked(c *cluster, namespace, name string) {
	w := c.deployment(namespace, name, "registry.example.com/"+name+":1",
		0)
	w.deployment.ManagedFields = writtenAgo(c, leftAge)
	c.list(w.objects())
	c.list(clusterService(c, namespace, name, 8080),
		clusterSlice(c, namespace, name))
	ing := scaleDownIngress(c, name)
	ing.Namespace = c.n(namespace)
	c.list(ing)
}
