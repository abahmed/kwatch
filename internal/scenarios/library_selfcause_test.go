package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// selfCauseScenarios are workloads that are their own root. Some say so
// in their own log (an unknown flag, a port already in use, a failed
// migration): the cause is the class the line states, told as likely.
// Others fail on an object they reference that does not exist: the
// object is the cause. The look-alikes must not be blamed on the
// workload: an optional reference that is absent, an object that was
// deleted and created again, a line that mentions configuration while
// an upstream object is what changed.
func selfCauseScenarios() []scenario {
	return append(ownLogScenarios(), missingRefScenarios()...)
}

// ownLogApp lists a new Deployment whose pods crash at start with the
// line; replicas pods run on two nodes. tune sets its pod template.
func ownLogApp(
	c *cluster, namespace, name string, replicas int32, line string,
	tune func(*corev1.PodSpec),
) *workload {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	c.after(time.Minute)
	w := c.deployment(namespace, name, "registry.example.com/"+name+":3.2",
		replicas)
	configTemplate(w, tune)
	w.setReady(0)
	c.create(w.objects())
	for restarts := int32(1); restarts <= 4; restarts++ {
		for i := range int(replicas) {
			pod := w.pod(i, "n"+itoa(i%2+1), startedNow,
				crashLoop(1, "Error", line, restarts))
			if restarts == 1 {
				c.create(pod)
			} else {
				c.update(pod)
			}
		}
		c.after(2 * time.Minute)
	}
	return w
}

func ownLogScenarios() []scenario {
	return []scenario{
		ownLogUnknownFlag(), ownLogPortInUse(), ownLogFailedMigration(),
		ownLogConfigEditUpstream(), ownLogRefusedSaysConfig(),
		ownLogUpstreamRolloutWins(),
	}
}

// ownLogUnknownFlag: a new Deployment's args name a flag the binary
// does not know; both replicas exit at start with the usage error.
func ownLogUnknownFlag() scenario {
	return scenario{
		expect: expectation{
			Name: "own-log-unknown-flag-new-deployment",
			Description: "A new Deployment passes --port to a binary that " +
				"does not know it; both replicas exit at start with " +
				"\"unknown flag\".",
			Root: "deployment/billing/invoicer", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"node//n1", "node//n2", "zone//zone-a"},
		},
		build: func(c *cluster) {
			ownLogApp(c, "billing", "invoicer", 2,
				"invoicer: error: unknown flag --port",
				func(spec *corev1.PodSpec) {
					spec.Containers[0].Args = []string{"--port=8080"}
				})
		},
	}
}

// ownLogPortInUse: the container starts two listeners on the same port
// and the second cannot bind; every replica fails the same way.
func ownLogPortInUse() scenario {
	return scenario{
		expect: expectation{
			Name: "own-log-port-already-in-use",
			Description: "Both replicas of a new Deployment exit at start " +
				"because the process cannot bind a port it opened twice.",
			Root: "deployment/data/exporter", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"node//n1", "node//n2", "zone//zone-a"},
		},
		build: func(c *cluster) {
			ownLogApp(c, "data", "exporter", 2,
				"listen tcp :9102: bind: address already in use", nil2)
		},
	}
}

// nil2 leaves a pod template as it is.
func nil2(*corev1.PodSpec) {}

// ownLogFailedMigration: the release runs its schema migration at
// start and the migration fails on a column the schema lacks.
func ownLogFailedMigration() scenario {
	return scenario{
		expect: expectation{
			Name: "own-log-failed-migration-at-start",
			Description: "A new Deployment runs its database migration at " +
				"start; it fails on a missing column and every replica " +
				"exits.",
			Root: "deployment/billing/ledger", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"node//n1", "node//n2", "zone//zone-a"},
		},
		build: func(c *cluster) {
			ownLogApp(c, "billing", "ledger", 2,
				"error: migration 0042_add_invoice_owner failed: column "+
					"\"owner_id\" does not exist", nil2)
		},
	}
}

// ownLogConfigEditUpstream: an edit to the ConfigMap the app mounts
// makes it exit with a line that says the configuration is invalid. The
// edit is upstream of the workload and the cause that wins.
func ownLogConfigEditUpstream() scenario {
	return scenario{
		expect: expectation{
			Name: "own-log-config-edit-upstream-wins",
			Description: "A ConfigMap edit breaks the file a new app mounts; " +
				"the pods exit with \"invalid configuration\". The edit, " +
				"not the log line, is the cause.",
			Root: "configmap/shop/frontend-config", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"deployment/shop/frontend", "node//n1"},
		},
		build: func(c *cluster) {
			cm := configMap(c, "shop", "frontend-config",
				map[string]string{"app.yaml": "max_connections: 100"})
			w := c.deployment("shop", "frontend",
				"registry.example.com/frontend:7.2", 2)
			configTemplate(w, func(spec *corev1.PodSpec) {
				spec.Volumes = []corev1.Volume{{Name: "config",
					VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.
						ConfigMapVolumeSource{LocalObjectReference: corev1.
						LocalObjectReference{Name: cm.Name}}}}}
			})
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"), cm)
			c.after(time.Minute)
			w.setReady(0)
			c.create(w.objects())
			born := c.now
			bornThen := func(c *cluster, pod *corev1.Pod) {
				at := metav1.NewTime(born)
				pod.CreationTimestamp, pod.Status.StartTime = at, &at
			}
			c.create(w.pod(0, "n1", bornThen), w.pod(1, "n2", bornThen))
			c.after(90 * time.Second)
			edited := last(c, cm)
			edited.Data["app.yaml"] = "max_connections: unlimited"
			c.update(edited)
			c.after(50 * time.Second)
			line := "fatal: invalid configuration: /etc/frontend/app.yaml: " +
				"max_connections must be a number"
			for _, restarts := range []int32{2, 4} {
				for i := range 2 {
					c.update(w.pod(i, "n"+itoa(i+1), bornThen,
						crashLoop(1, "Error", line, restarts)))
				}
				w.setReady(0)
				c.update(w.deployment, w.replicaSet)
				c.after(2 * time.Minute)
			}
		},
	}
}

// ownLogRefusedSaysConfig: the line mentions the configuration but is
// a refused connection to a database outside the cluster, which can
// have an upstream cause nobody here can see: no cause is stated.
func ownLogRefusedSaysConfig() scenario {
	return scenario{
		expect: expectation{
			Name: "own-log-refused-connection-names-config",
			Description: "A new Deployment exits at start with \"invalid " +
				"configuration\" followed by a refused connection to a " +
				"database address; the cause stays unstated.",
			Root: "unknown", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "node//n2", "zone//zone-a"},
		},
		build: func(c *cluster) {
			ownLogApp(c, "billing", "reports", 2,
				"fatal: invalid configuration: cannot reach the database "+
					"at 10.20.3.8:5432: connection refused", nil2)
		},
	}
}

// ownLogUpstreamRolloutWins: the settings service is released with an
// image that crashes at start, so Service settings has no ready
// endpoints. The API that reads its configuration from it exits with a
// line that says the configuration is invalid. The release of the
// service, not the API's own log line, is the cause.
func ownLogUpstreamRolloutWins() scenario {
	return scenario{
		expect: expectation{
			Name: "own-log-upstream-rollout-wins",
			Description: "A release of the settings service crashes it; " +
				"the API that loads its configuration from the Service " +
				"exits with \"invalid configuration\".",
			Root: "deployment/shop/settings", Tier: "notify",
			MaxMessages:  3,
			MustNotBlame: []string{"deployment/shop/api", "node//n1"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			settings := c.deployment("shop", "settings",
				"registry.example.com/settings:8", 1)
			c.list(settings.objects())
			pod := settings.pod(0, "n1")
			c.list(pod, clusterService(c, "shop", "settings", 8080),
				trafficSlice(c, "settings", pod))
			api := c.deployment("shop", "api",
				"registry.example.com/api:5", 2)
			configTemplate(api, func(spec *corev1.PodSpec) {
				spec.Containers[0].Env = []corev1.EnvVar{{
					Name: "SETTINGS_ADDR", Value: c.n("settings") + ":8080"}}
			})
			c.list(api.objects())
			c.list(api.pod(0, "n1"), api.pod(1, "n1"))
			c.after(10 * time.Minute)
			rs := settings.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Image = "registry.example.com/settings:9"
			})
			c.update(settings.deployment)
			c.create(rs)
			for restarts := int32(1); restarts <= 5; restarts++ {
				broken := settings.pod(0, "n1", startedNow, crashLoop(2,
					"Error", "panic: runtime error: slice bounds out of "+
						"range [:7] with capacity 4", restarts))
				if restarts == 1 {
					c.create(broken)
				} else {
					c.update(broken)
				}
				settings.setReady(0)
				c.update(settings.deployment, settings.replicaSet)
				c.update(trafficUnreadySlice(c, "settings", broken))
				for replica := range 2 {
					c.update(api.pod(replica, "n1", crashLoop(1, "Error",
						"fatal: invalid configuration: no settings "+
							"returned by "+c.n("settings")+":8080",
						restarts)))
				}
				api.setReady(0)
				c.update(api.objects())
				c.after(time.Minute)
			}
		},
	}
}
