package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// memoryScenarios are failures a workload had before: what ended them then
// is evidence now.
func memoryScenarios() []scenario {
	return []scenario{curedBefore(), curedBeforeByWhatDidNotMove(),
		initMemoryKillUnrecorded()}
}

// flagsAndKey is a Deployment that reads a ConfigMap and a Secret.
type flagsAndKey struct {
	c      *cluster
	w      *workload
	flags  *corev1.ConfigMap
	secret *corev1.Secret
}

func newFlagsAndKey(c *cluster) *flagsAndKey {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	f := &flagsAndKey{c: c}
	f.flags = configMap(c, "shop", "checkout-flags",
		map[string]string{"FLAG_NEW_TAX": "off"})
	f.secret = configSecret(c, "shop", "checkout-keys", "signing-key")
	f.w = c.deployment("shop", "checkout",
		"registry.example.com/checkout:8.4", 2)
	configTemplate(f.w, func(spec *corev1.PodSpec) {
		advEnvFromConfigMap(f.flags.Name)(spec)
		spec.Containers[0].Env = []corev1.EnvVar{configSecretEnv(
			"SIGNING_KEY", f.secret.Name, "signing-key")}
	})
	c.list(f.flags, f.secret, f.w.deployment, f.w.replicaSet)
	c.list(f.w.pod(0, "n1"), f.w.pod(1, "n2"))
	c.after(2 * time.Minute)
	return f
}

func (f *flagsAndKey) setFlag(value string) {
	edited := last(f.c, f.flags)
	edited.Data["FLAG_NEW_TAX"] = value
	f.c.update(edited)
}

func (f *flagsAndKey) rotate() {
	rotated := last(f.c, f.secret)
	rotated.Data["signing-key"] = []byte("key-" + f.c.now.String())
	f.c.update(rotated)
}

// crash restarts the Deployment and crashes both pods for a while.
func (f *flagsAndKey) crash() {
	f.replace(notReady)
	for restarts := int32(1); restarts <= 6; restarts++ {
		state := crashLoop(1, "Error",
			"fatal: initialization failed (exit 1)", restarts)
		f.c.update(f.w.pod(0, "n1", startedNow, state),
			f.w.pod(1, "n2", startedNow, state))
		f.w.setReady(0)
		f.c.update(f.w.objects())
		f.c.after(90 * time.Second)
	}
}

// recover restarts the Deployment and its pods run.
func (f *flagsAndKey) recover() {
	f.replace()
	f.w.setReady(2)
	f.c.update(f.w.objects())
}

func (f *flagsAndKey) replace(states ...podState) {
	old := []*corev1.Pod{f.w.pod(0, "n1"), f.w.pod(1, "n2")}
	advRestart(f.c, f.w)
	states = append([]podState{startedNow}, states...)
	f.c.create(f.w.pod(0, "n1", states...), f.w.pod(1, "n2", states...))
	f.c.remove(old[0], old[1])
}

// curedBefore: the flag broke checkout two days ago and putting it back
// cured it. Now the flag and the key change together and the log names
// neither: the flag is the one that did this before.
func curedBefore() scenario {
	return scenario{
		expect: expectation{
			Name: "two-config-edits-one-broke-it-before",
			Description: "A ConfigMap edit and a Secret rotation land " +
				"together; reverting the ConfigMap cured the same crash " +
				"two days before.",
			Root: "configmap/shop/checkout-flags", Tier: "notify",
			MaxMessages: 4,
			MustNotBlame: []string{"secret/shop/checkout-keys", "node//n1",
				"node//n2", "deployment/shop/checkout"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			f := firstFlagOutage(c)
			f.setFlag("on")
			c.after(40 * time.Second)
			f.rotate()
			c.after(20 * time.Second)
			f.crash()
		},
	}
}

// firstFlagOutage breaks checkout with the flag, puts it back and lets
// two days pass.
func firstFlagOutage(c *cluster) *flagsAndKey {
	f := newFlagsAndKey(c)
	f.setFlag("on")
	c.after(20 * time.Second)
	f.crash()
	f.setFlag("off")
	c.after(20 * time.Second)
	f.recover()
	c.after(48 * time.Hour)
	return f
}

// curedBeforeByWhatDidNotMove is its look-alike: this time only the key
// changed, so the memory of the flag says nothing.
func curedBeforeByWhatDidNotMove() scenario {
	return scenario{
		expect: expectation{
			Name: "other-config-edit-than-the-one-before",
			Description: "A Secret rotation crashes a Deployment that a " +
				"ConfigMap edit had crashed two days before.",
			Root: "configmap/shop/checkout-flags", Tier: "notify",
			OtherRoots:   []string{"secret/shop/checkout-keys"},
			MaxMessages:  5,
			MustNotBlame: []string{"node//n1", "node//n2"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			f := firstFlagOutage(c)
			f.rotate()
			c.after(20 * time.Second)
			f.crash()
		},
	}
}
