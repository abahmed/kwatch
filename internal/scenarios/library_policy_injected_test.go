package scenarios

import (
	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
)

// agentInjector is the mutating webhook configuration that adds a node
// agent socket volume to the pods of every namespace. A failure policy of
// Ignore keeps pod creation working when the injector is down.
func agentInjector(c *cluster, socket string,
) *admissionv1.MutatingWebhookConfiguration {
	ignore := admissionv1.Ignore
	none := admissionv1.SideEffectClassNone
	meta := clusterMeta(c, "", "agent-injector", "hook")
	meta.Annotations = map[string]string{
		"injector.example.com/socket": socket}
	editedBy(c, &meta, "bob")
	return &admissionv1.MutatingWebhookConfiguration{ObjectMeta: meta,
		Webhooks: []admissionv1.MutatingWebhook{{
			Name: "inject.example.com", FailurePolicy: &ignore,
			SideEffects: &none,
			Rules: []admissionv1.RuleWithOperations{{
				Operations: []admissionv1.OperationType{
					admissionv1.Create},
				Rule: admissionv1.Rule{APIGroups: []string{""},
					APIVersions: []string{"v1"},
					Resources:   []string{"pods"}}}},
			AdmissionReviewVersions: []string{"v1"},
			ClientConfig: admissionv1.WebhookClientConfig{
				Service: &admissionv1.ServiceReference{
					Namespace: c.n("mesh"), Name: c.n("injector")}}}}}
}

// injectedHostVolumeRefused: a mutating webhook adds a hostPath volume
// to the pods of the api-service Deployment, which does not declare it.
// The restricted Pod Security level of namespace shop, labelled long
// before, refuses those pods with a message naming the volume. The
// namespace works as meant; the webhook that injected the volume is the
// change to undo, so it is the root.
func injectedHostVolumeRefused() scenario {
	const label = "pod-security.kubernetes.io/enforce"
	return scenario{
		expect: expectation{
			Name: "injected-host-volume-refused-by-pod-security",
			Description: "A mutating webhook adds a hostPath volume " +
				"the Deployment does not declare; Pod Security of " +
				"the namespace refuses the new pods.",
			Root: "mutatingwebhookconfiguration//agent-injector",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"namespace//shop", "node//n1",
				"deployment/shop/api-service"},
		},
		build: func(c *cluster) {
			c.list(namespaceOf(c, "shop",
				map[string]string{label: "restricted"}))
			c.list(agentInjector(c, "/run/agent-a"))
			injectorBackend(c)
			policyDenied(c, "shop", "api-service", func(c *cluster) {
				c.update(agentInjector(c, "/run/agent-b"))
			}, "violates PodSecurity \"restricted:latest\": restricted "+
				"volume types (volume \"agent-socket\" uses restricted "+
				"volume type \"hostPath\")")
		},
	}
}

// injectorBackend runs the injector's two healthy replicas behind the
// Service the webhook calls, so the backend is not what fails.
func injectorBackend(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	backend := c.deployment("mesh", "injector",
		"registry.example.com/injector:2", 2)
	admissionServes(backend, 8443)
	c.list(backend.objects())
	pods := []*corev1.Pod{backend.pod(0, "n1"), backend.pod(1, "n1")}
	c.list(pods[0], pods[1])
	c.list(clusterService(c, "mesh", "injector", 8443))
	c.list(admissionSlice(c, "mesh", "injector", 8443, pods...))
}
