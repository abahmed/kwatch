package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// negativeWorkloadScenarios hold look-alikes of the rules that blame a
// workload's own probe settings.
func negativeWorkloadScenarios() []scenario {
	return []scenario{negProbePortDatabaseDown(), negProbePortNodeNetwork(),
		negProbePortSlowStartQuiet(),
		negStartupBudgetOneKillQuiet()}
}

const negDB = "10.20.4.8:5432"

// negProbePortDatabaseDown: two services serve their readiness probe on
// an admin port they do not declare, as they always have. Their
// database refuses connections, they exit at start, and the probe is
// refused because nothing runs. The database is the root.
func negProbePortDatabaseDown() scenario {
	return scenario{
		expect: expectation{
			Name: "probe-undeclared-port-database-refused",
			Description: "Two services probe an undeclared admin port " +
				"that worked for months; their shared database refuses " +
				"connections so they exit at start and the probes are " +
				"refused.",
			Root: "external-endpoint//" + negDB, Tier: "notify",
			MaxMessages: 3, MustNotBlame: []string{"node//n1",
				"deployment/shop/orders", "deployment/shop/billing"},
		},
		build: buildNegProbeDatabase,
	}
}

// negAdminProbe declares port 8080 and probes the admin port 8081.
func negAdminProbe(spec *corev1.PodSpec) {
	configProbe(spec, 8081)
}

func buildNegProbeDatabase(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	apps := []*workload{
		c.deployment("shop", "orders", "registry.example.com/orders:4", 2),
		c.deployment("shop", "billing", "registry.example.com/billing:7", 2),
	}
	for _, w := range apps {
		configTemplate(w, negAdminProbe)
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	}
	db := inventory.CoreID(kube.KindExternalEndpoint, "", negDB)
	c.after(time.Minute)
	for restarts := int32(1); restarts <= 5; restarts++ {
		c.probe(db, "dial tcp "+negDB+": connect: connection refused")
		for _, w := range apps {
			negRefusedRound(c, w, restarts)
		}
		c.after(time.Minute)
	}
}

// negRefusedRound crashes both replicas of w on the refused database and
// records the refused readiness probe of the first.
func negRefusedRound(c *cluster, w *workload, restarts int32) {
	line := "fatal: dial tcp " + negDB + ": connect: connection refused"
	for i, node := range []string{"n1", "n2"} {
		c.update(w.pod(i, node, crashLoop(1, "Error", line, restarts)))
	}
	w.setReady(0)
	c.update(w.objects())
	pod := last(c, w.pod(0, "n1"))
	ev := c.warningEvent(pod, "Pod", "Unhealthy",
		"Readiness probe failed: Get \"http://10.244.0.9:8081/healthz\": "+
			"dial tcp 10.244.0.9:8081: connect: connection refused",
		"kubelet", restarts*3)
	ev.InvolvedObject.FieldPath = "spec.containers{app}"
	c.warn(ev)
}

// negProbePortNodeNetwork: service-a probes an admin port it does not
// declare, as it always has, and the probe works on n1 and n2. n3 loses
// its pod network: service-a's probe there times out and the replicas
// of two other workloads time out dialing the cache.
func negProbePortNodeNetwork() scenario {
	return scenario{
		expect: expectation{
			Name: "probe-undeclared-port-one-node-network-lost",
			Description: "A probe on an undeclared admin port works on " +
				"two nodes and times out on the third, where other " +
				"workloads also time out dialing the cache.",
			Root: "node//n3", Tier: "notify", MaxMessages: 3,
			Ambiguous: true,
			MustNotBlame: []string{"deployment/shop/service-a",
				"service/shop/cache", "zone//zone-a"},
		},
		build: func(c *cluster) {
			pool := negNetworkPool(c)
			c.after(3 * time.Minute)
			negNetworkRounds(c, pool, 5)
		},
	}
}

// negNetworkPool lists a cache and three workloads with a replica on each
// of three nodes; the first probes the undeclared admin port.
func negNetworkPool(c *cluster) []*workload {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"),
		c.node("n3", "zone-a"))
	cache := c.deployment("shop", "cache", "registry.example.com/cache:7", 1)
	c.list(cache.objects())
	c.list(cache.pod(0, "n1"))
	svc := clusterService(c, "shop", "cache", 6379)
	svc.Spec.ClusterIP = rcaCacheAddress
	c.list(svc, clusterSlice(c, "shop", "cache", cache.pod(0, "n1")))
	var pool []*workload
	for i, name := range []string{"service-a", "api", "worker"} {
		w := c.deployment("shop", name,
			"registry.example.com/"+name+":4", 3)
		if i == 0 {
			configTemplate(w, negAdminProbe)
		}
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n2"), w.pod(2, "n3"))
		pool = append(pool, w)
	}
	return pool
}

// negNetworkRounds fails the replicas on n3: service-a's probe times out
// on the admin port, the others time out dialing the cache.
func negNetworkRounds(c *cluster, pool []*workload, rounds int32) {
	timeout := "dial tcp " + rcaCacheAddress + ":6379: i/o timeout"
	began := c.now
	probe := "Readiness probe failed: Get \"http://10.244.2.14:8081/" +
		"healthz\": dial tcp 10.244.2.14:8081: i/o timeout"
	for round := int32(1); round <= rounds; round++ {
		pod := pool[0].pod(2, "n3", notReadySince(began))
		c.update(pod)
		ev := c.warningEvent(pod, "Pod", "Unhealthy", probe, "kubelet",
			round*3)
		ev.InvolvedObject.FieldPath = "spec.containers{app}"
		c.warn(ev)
		pool[0].setReady(2)
		c.update(pool[0].objects())
		for _, w := range pool[1:] {
			c.update(w.pod(2, "n3", crashLoop(1, "Error", timeout, round)))
			w.setReady(2)
			c.update(w.objects())
		}
		c.after(time.Minute)
	}
}

// negProbePortSlowStartQuiet: a rolling update of a service that serves
// its readiness probe on an undeclared admin port. The new JVMs refuse
// the probe for their first minute and a half, then answer; the old
// pods serve throughout.
func negProbePortSlowStartQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "probe-undeclared-port-slow-start-quiet",
			Description: "New pods refuse a probe on an undeclared " +
				"admin port while the JVM starts, then become ready; " +
				"the rollout completes.",
			Quiet: true, Tail: duration(30 * time.Minute),
		},
		build: buildNegSlowStart,
	}
}

func buildNegSlowStart(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "api", "registry.example.com/api:5", 2)
	configTemplate(w, negAdminProbe)
	c.list(w.objects())
	old := []*corev1.Pod{w.pod(0, "n1"), w.pod(1, "n2")}
	c.list(old[0], old[1])
	c.after(time.Minute)
	rs := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/api:6"
	})
	c.update(w.deployment)
	c.create(rs)
	c.create(w.pod(0, "n1", startedNow, notReady),
		w.pod(1, "n2", startedNow, notReady))
	for round := int32(1); round <= 2; round++ {
		c.after(20 * time.Second)
		for i, node := range []string{"n1", "n2"} {
			pod := last(c, w.pod(i, node))
			ev := c.warningEvent(pod, "Pod", "Unhealthy",
				"Readiness probe failed: Get \"http://10.244.0.9:8081/"+
					"healthz\": dial tcp 10.244.0.9:8081: connect: "+
					"connection refused", "kubelet", round*3)
			ev.InvolvedObject.FieldPath = "spec.containers{app}"
			c.warn(ev)
		}
	}
	c.after(30 * time.Second)
	c.update(w.pod(0, "n1", startedNow), w.pod(1, "n2", startedNow))
	c.remove(old[0], old[1])
	w.setReady(2)
	c.update(w.objects())
}

// negStartupBudgetOneKillQuiet: ready replicas of api took 75 seconds to
// start, but its startup probe gives up after 30. A new replica is
// killed once while a cache warms, starts again and is ready within the
// minute: one restart of one pod is not an outage.
func negStartupBudgetOneKillQuiet() scenario {
	return scenario{
		expect: expectation{
			Name: "startup-budget-short-one-replica-restarts-once-quiet",
			Description: "One new replica is killed once by a startup " +
				"probe that allows 30s and starts fine on its second " +
				"run; the other replicas are ready.",
			Quiet: true, Tail: duration(30 * time.Minute),
		},
		build: buildNegStartupBudget,
	}
}

func buildNegStartupBudget(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "api", "registry.example.com/api:5", 2)
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.Containers[0].StartupProbe = &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{
				HTTPGet: &corev1.HTTPGetAction{Path: "/healthz",
					Port: intstr.FromInt32(8080)}},
			PeriodSeconds: 10, FailureThreshold: 3,
		}
	})
	c.list(w.objects())
	c.list(w.pod(0, "n1", readyAfter(75*time.Second)),
		w.pod(1, "n2", readyAfter(75*time.Second)))
	c.after(time.Minute)
	setReplicas(w, 3)
	w.setReady(2)
	c.update(w.objects())
	killed := "Startup probe failed: Get \"http://10.244.0.12:8080" +
		"/healthz\": context deadline exceeded"
	c.update(w.pod(2, "n1", startedNow, crashLoop(137, "Error", killed, 1)))
	c.after(40 * time.Second)
	c.update(w.pod(2, "n1", startedNow))
	w.setReady(3)
	c.update(w.objects())
}
