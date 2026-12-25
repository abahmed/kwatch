package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// tieSettledByLog: the two equally plausible edits of advTwoCauses, but
// the whole log names the flag one of them changed. The first error line,
// all the engine reads on its own, does not.
func tieSettledByLog() scenario {
	return scenario{
		expect: expectation{
			Name: "two-config-edits-log-names-one",
			Description: "A ConfigMap edit and a Secret rotation land " +
				"together before a restart; a look at the whole log finds " +
				"the changed flag's name.",
			Root: "configmap/shop/checkout-flags", Tier: "notify",
			MaxMessages: 2,
			// Both edits are possible until the log is read.
			RevisesRoot: true,
			// The first message names the Secret too, as a possibility.
			MustNotBlame: []string{"node//n1", "node//n2",
				"deployment/shop/checkout"},
			Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			twoCauses(c, func() {
				c.emit(kube.CauseCheckNote(inventory.CoreID(
					kube.KindConfigMap, "shop", c.n("checkout-flags")),
					kube.CauseCheck{Kind: kube.CheckedLogNames,
						Blames: true, At: c.now.UTC()}))
			})
		},
	}
}

// twoCauses is the story of advTwoCauses; checked, when set, runs after
// the second crash.
func twoCauses(c *cluster, checked func()) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	cm := configMap(c, "shop", "checkout-flags",
		map[string]string{"FLAG_NEW_TAX": "off"})
	secret := configSecret(c, "shop", "checkout-keys",
		"signing-key")
	w := c.deployment("shop", "checkout",
		"registry.example.com/checkout:8.4", 2)
	configTemplate(w, func(spec *corev1.PodSpec) {
		advEnvFromConfigMap(cm.Name)(spec)
		spec.Containers[0].Env = []corev1.EnvVar{
			configSecretEnv("SIGNING_KEY", secret.Name,
				"signing-key")}
	})
	c.list(cm, secret, w.deployment, w.replicaSet)
	c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	c.after(2 * time.Minute)
	editedMap := last(c, cm)
	editedMap.Data["FLAG_NEW_TAX"] = "on"
	c.update(editedMap)
	c.after(40 * time.Second)
	rotated := last(c, secret)
	rotated.Data["signing-key"] = []byte("rotated-key")
	c.update(rotated)
	c.after(20 * time.Second)
	advRestart(c, w)
	crash := "fatal: initialization failed (exit 1)"
	for restarts := int32(1); restarts <= 10; restarts++ {
		c.update(w.pod(0, "n1", startedNow, crashLoop(1, "Error",
			crash, restarts)), w.pod(1, "n2", startedNow,
			crashLoop(1, "Error", crash, restarts)))
		w.setReady(0)
		c.update(w.objects())
		if restarts == 2 && checked != nil {
			checked()
		}
		c.after(90 * time.Second)
	}
}
