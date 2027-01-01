package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// operatorHelperScenarios are operators whose release runs a helper
// beside the controller. The helper's failure explains nothing the
// controller reconciles.
func operatorHelperScenarios() []scenario {
	return []scenario{certHelperUnreadyOldSync()}
}

// certHelperUnreadyOldSync: an operator's release runs its controller
// and a certificate helper, both labelled with the release name. The
// controller is healthy; ten minutes in, the helper's readiness check
// starts to answer HTTP 500, for 45 minutes. An object of the operator
// has failed to sync for a year: the outside store has no such secret.
// The helper does not reconcile it, and it failed long before the
// helper did.
func certHelperUnreadyOldSync() scenario {
	return scenario{
		expect: expectation{
			Name: "operator-cert-helper-unready-old-sync-failure",
			Description: "An operator's certificate helper fails its " +
				"readiness check while its controller is healthy; an " +
				"object of the operator has failed to sync for a year " +
				"for want of a secret in the outside store.",
			Root: "deployment/external-secrets/cert-helper",
			// Its own failure, not the helper's: neither the helper nor
			// the healthy controller and store explain it.
			OtherRoots: []string{
				"externalsecret.external-secrets.io/app-a/credentials"},
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"deployment/external-secrets/operator",
				"clustersecretstore.external-secrets.io//vault"},
			Tail: duration(30 * time.Minute),
		},
		build: buildCertHelperUnreadyOldSync,
	}
}

func buildCertHelperUnreadyOldSync(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	operatorPods(c, "operator", "external-secrets", false)
	helper := operatorPods(c, "cert-helper", "cert-helper", true)
	store := g17Obj(c, "external-secrets.io/v1beta1", "ClusterSecretStore",
		"", "vault", map[string]any{})
	clusterCondition(store, "Ready", "True", "Valid",
		"store validated", c.start.Add(-400*24*time.Hour))
	sync := failedSync(c, c.start.Add(-365*24*time.Hour))
	c.list(store, sync)
	c.after(10 * time.Minute)
	probe := "Readiness probe failed: HTTP probe failed with " +
		"statuscode: 500"
	pod := helper.pod(0, "n1", startedNow, notReady)
	helper.setReady(0)
	c.update(helper.objects())
	c.update(pod)
	for n := int32(1); n <= 45; n++ {
		c.after(time.Minute)
		ev := c.warningEvent(pod, "Pod", "Unhealthy", probe, "kubelet",
			n*6)
		ev.InvolvedObject.FieldPath = "spec.containers{app}"
		c.warn(ev)
		if n%5 == 0 {
			c.warn(c.warningEvent(sync, "ExternalSecret",
				"UpdateFailed", "Secret does not exist",
				"external-secrets", n/5))
		}
	}
}

// operatorPods lists a one-replica Deployment of the operator's
// release whose pods carry the chart's name and release labels, with
// a readiness check on /readyz; probed adds the check.
func operatorPods(c *cluster, name, label string, probed bool) *workload {
	w := c.deployment("external-secrets", name,
		"registry.example.com/secrets-operator:0.10", 1)
	labels := w.deployment.Spec.Template.Labels
	labels["app.kubernetes.io/name"] = label
	labels["app.kubernetes.io/instance"] = "external-secrets"
	configTemplate(w, func(spec *corev1.PodSpec) {
		if !probed {
			return
		}
		spec.Containers[0].ReadinessProbe = &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
				Path: "/readyz", Port: intstr.FromInt32(8081)}},
			PeriodSeconds: 10, FailureThreshold: 3,
		}
	})
	c.list(w.objects())
	c.list(w.pod(0, "n1"))
	return w
}

// failedSync is an ExternalSecret of app-a whose store has had no such
// secret since the given time.
func failedSync(c *cluster, since time.Time) *unstructured.Unstructured {
	u := g17Obj(c, "external-secrets.io/v1beta1", "ExternalSecret",
		"app-a", "credentials", map[string]any{"spec": map[string]any{
			"secretStoreRef": map[string]any{"name": c.n("vault"),
				"kind": "ClusterSecretStore"},
			"target": map[string]any{"name": c.n("credentials")}}})
	clusterCondition(u, "Ready", "False", "SecretSyncedError",
		"could not get secret data from provider", since)
	return u
}
