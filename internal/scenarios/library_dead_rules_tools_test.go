package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// toolScenarios are installed tools (cert-manager) whose own failure
// leaves pods waiting for a Secret that does not exist. The tool is the
// root; the missing Secret is only the symptom.
func toolScenarios() []scenario {
	return append(append([]scenario{certManagerDown(),
		fluxChartVersionMissing()},
		toolRefScenarios()...), operatorHelperScenarios()...)
}

// secretWaiters lists a Deployment of two pods that cannot start for
// want of secrets, mounted as volumes. None of them exists.
func secretWaiters(
	c *cluster, namespace, name string, secrets ...string,
) *workload {
	w := c.deployment(namespace, name,
		"registry.example.com/"+name+":3.2", 2)
	configTemplate(w, func(spec *corev1.PodSpec) {
		for _, secret := range secrets {
			spec.Volumes = append(spec.Volumes, corev1.Volume{Name: secret,
				VolumeSource: corev1.VolumeSource{Secret: &corev1.
					SecretVolumeSource{SecretName: c.n(secret)}}})
		}
	})
	c.list(w.objects())
	return w
}

// secretWaiting keeps both pods of w in ContainerCreating, the kubelet
// reporting the missing secret, for rounds minutes.
func secretWaiting(c *cluster, w *workload, secret string, rounds int32) {
	for n := int32(1); n <= rounds; n++ {
		g17State(c, w, 2, gapPending(waiting("ContainerCreating", "")))
		gapKubelet(c, w.pod(0, "n1"), "FailedMount", "MountVolume.SetUp "+
			"failed for volume \""+c.n(secret)+"\" : secret \""+
			c.n(secret)+"\" not found", n)
		c.after(time.Minute)
	}
}

// toolController is a healthy controller Deployment of a tool, its pods
// labelled as the tool's chart labels them.
func toolController(c *cluster, namespace, name, label string) *workload {
	w := c.deployment(namespace, name,
		"registry.example.com/"+name+":1.14", 1)
	w.deployment.Spec.Template.Labels["app.kubernetes.io/name"] = label
	configTemplate(w, func(*corev1.PodSpec) {})
	c.list(w.objects())
	c.list(w.pod(0, "n1"))
	return w
}

// readyIssuer is a ClusterIssuer whose account was registered an hour
// before the scenario starts.
func readyIssuer(c *cluster, name string) *unstructured.Unstructured {
	issuer := g17Obj(c, "cert-manager.io/v1", "ClusterIssuer", "", name,
		map[string]any{})
	clusterCondition(issuer, "Ready", "True", "ACMEAccountRegistered",
		"The ACME account was registered", c.start.Add(-time.Hour))
	return issuer
}

func certificate(
	c *cluster, namespace, name, issuer string, ready bool,
) *unstructured.Unstructured {
	u := g17Obj(c, "cert-manager.io/v1", "Certificate", namespace, name,
		map[string]any{"spec": map[string]any{
			"secretName": c.n(name), "dnsNames": []any{name + ".example.com"},
			"issuerRef": map[string]any{"name": c.n(issuer),
				"kind": "ClusterIssuer", "group": "cert-manager.io"}}})
	if !ready {
		clusterCondition(u, "Ready", "False", "Pending",
			"Issuing certificate as Secret does not exist", c.now)
	}
	return u
}

// certManagerDown: the cert-manager controller Deployment has no ready
// pod after its node pool was resized. Certificates stop being
// reconciled and the pods that mount their Secrets wait. The controller
// is the root, not the Certificates it cannot reconcile.
func certManagerDown() scenario {
	return scenario{
		expect: expectation{
			Name: "cert-manager-controller-down-pods-wait-for-secret",
			Description: "The cert-manager controller crash-loops; a " +
				"new Certificate is never issued and the pods that " +
				"mount its Secret wait.",
			Root: "deployment/cert-manager/cert-manager",
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{
				"certificate.cert-manager.io/shop/api-tls",
				"deployment/shop/api", "node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: buildCertManagerDown,
	}
}

func buildCertManagerDown(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	ctl := toolController(c, "cert-manager", "cert-manager", "cert-manager")
	c.list(readyIssuer(c, "corp-ca"))
	c.after(10 * time.Minute)
	api := secretWaiters(c, "shop", "api", "api-tls")
	c.list(certificate(c, "shop", "api-tls", "corp-ca", false))
	for n := int32(1); n <= 12; n++ {
		c.update(ctl.pod(0, "n1", crashLoop(1, "Error",
			"error: leader election lost", n)))
		ctl.setReady(0)
		c.update(ctl.objects())
		secretWaiting(c, api, "api-tls", 1)
	}
}
