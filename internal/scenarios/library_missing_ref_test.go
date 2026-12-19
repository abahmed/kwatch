package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// missingRefScenarios are look-alikes of a workload that fails on an
// object it references that does not exist. The engine already names
// the object when the pods fail on it; these two are only the cases
// where an absent or briefly absent object is no cause.
func missingRefScenarios() []scenario {
	return []scenario{missingRefOptionalQuiet(),
		missingRefSecretRecreated()}
}

// missingRefOptionalQuiet: the Deployment references a ConfigMap marked
// optional that nobody created; the kubelet starts the pods without it.
func missingRefOptionalQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "missing-ref-optional-configmap-quiet",
			Description: "Healthy pods reference an optional ConfigMap " +
				"that does not exist.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "api",
				"registry.example.com/api:1.0", 2)
			optional := true
			configTemplate(w, func(spec *corev1.PodSpec) {
				spec.Containers[0].EnvFrom = []corev1.EnvFromSource{{
					ConfigMapRef: &corev1.ConfigMapEnvSource{
						LocalObjectReference: corev1.LocalObjectReference{
							Name: c.n("feature-flags")},
						Optional: &optional}}}
			})
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(30 * time.Minute)
		},
	}
}

// missingRefSecretRecreated: a Secret is deleted and created again by
// its operator within a minute; a pod created in between waits and then
// starts. The object came back, so nothing is blamed.
func missingRefSecretRecreated() scenario {
	return scenario{
		expect: expectation{
			Name: "missing-ref-secret-recreated-within-window",
			Description: "A Secret is deleted and created again within a " +
				"minute; one pod created in between starts late.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			secret := configSecret(c, "shop", "db-creds", "url")
			w := c.deployment("shop", "api",
				"registry.example.com/api:1.0", 2)
			configTemplate(w, func(spec *corev1.PodSpec) {
				spec.Containers[0].EnvFrom = []corev1.EnvFromSource{{
					SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.
						LocalObjectReference{Name: secret.Name}}}}
			})
			c.list(secret)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(10 * time.Minute)
			c.remove(secret)
			c.after(20 * time.Second)
			c.create(configSecret(c, "shop", "db-creds", "url"))
		},
	}
}
