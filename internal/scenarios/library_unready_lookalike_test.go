package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// unreadyCallerLookalikeScenarios hold the endpoint rules of unready
// callers off a workload whose own release is what keeps a pod unready.
func unreadyCallerLookalikeScenarios() []scenario {
	return []scenario{rolloutUnreadyWhileDependencyDown(),
		ceilingWithDependencyBlip(), dnsDownCallersUnready(),
		dnsDownCallersRefused(), dnsDownProbesOnly()}
}

// lookalikeProbe is the readiness check of the new release timing out.
const lookalikeProbe = "Readiness probe failed: Get \"http://10.244.2.6:" +
	"8080/ready\": context deadline exceeded (Client.Timeout exceeded " +
	"while awaiting headers)"

// rolloutUnreadyWhileDependencyDown: the orders API rolls out 3.2, and
// its one new pod runs but never turns ready, its readiness check timing
// out. The database the API is configured to call stops answering
// kwatch's probe at the same time. The two old pods call the same
// database and stay ready, so the database is not what keeps the new pod
// unready: the release is. The database's own outage is its own incident.
func rolloutUnreadyWhileDependencyDown() scenario {
	return scenario{
		expect: expectation{
			Name: "rollout-unready-while-dependency-down",
			Description: "A release's one new pod never turns ready, " +
				"its readiness check timing out, while the database " +
				"the workload calls stops answering kwatch's probe; " +
				"the old pods calling it stay ready.",
			Root: "deployment/orders/api", Tier: "notify",
			OtherRoots:   []string{"external-endpoint//" + ordersDatabase},
			MaxMessages:  3,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: buildRolloutUnreadyWhileDependencyDown,
	}
}

func buildRolloutUnreadyWhileDependencyDown(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	api := dependencyApp(c)
	oldRS := api.replicaSet
	old := []*corev1.Pod{api.pod(0, "n1"), api.pod(1, "n1")}
	c.after(time.Minute)
	newRS := api.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/api:3.2"
	})
	surgeStatus(api)
	c.update(api.deployment)
	c.create(newRS)
	c.create(api.pod(0, "n2", startedNow, notReady))
	db := inventory.CoreID(kube.KindExternalEndpoint, "", ordersDatabase)
	for round := int32(1); round <= 6; round++ {
		c.probe(db, "dial tcp: i/o timeout")
		pod := api.pod(0, "n2", notReady)
		c.update(pod)
		c.warn(c.warningEvent(pod, "Pod", "Unhealthy", lookalikeProbe,
			"kubelet", round*3))
		c.update(oldRS, old[0], old[1])
		c.after(time.Minute)
	}
}

// surgeStatus is a rollout of one surge pod that is not ready: three
// replicas, one updated, the two old ones ready.
func surgeStatus(w *workload) {
	d, rs := w.deployment, w.replicaSet
	d.Status.Replicas, d.Status.UpdatedReplicas = 3, 1
	d.Status.ReadyReplicas, d.Status.AvailableReplicas = 2, 2
	d.Status.UnavailableReplicas = 1
	rs.Status.Replicas = 1
	rs.Status.ReadyReplicas, rs.Status.AvailableReplicas = 0, 0
}

// ceilingWithDependencyBlip: the autoscaler is at its ceiling while the
// replicas time out, and kwatch's probe of the database they call fails
// once, then answers again. One failed probe is no outage: the limit is
// too low, and the database is never blamed.
func ceilingWithDependencyBlip() scenario {
	return scenario{
		expect: expectation{
			Name: "ceiling-with-dependency-blip",
			Description: "An HPA at its maximum while the replicas time " +
				"out, and kwatch's probe of the database they call " +
				"fails once before it answers again.",
			Root: "horizontalpodautoscaler/orders/worker", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"node//w7", "node//w8",
				"external-endpoint//" + ordersDatabase},
		},
		build: func(c *cluster) {
			ceilingWithProbes(c, func(round int32) string {
				if round == 1 {
					return "dial tcp: i/o timeout"
				}
				return ""
			})
		},
	}
}

// dnsDownCallersUnready: CoreDNS crash-loops. kwatch's probe of the
// database the orders API calls fails on its name lookup, and the API's
// pods keep running but turn unready, their readiness checks timing out
// on the same lookups. The database answers whoever can find it: cluster
// DNS is the root.
func dnsDownCallersUnready() scenario {
	return scenario{
		expect: expectation{
			Name: "coredns-down-callers-unready",
			Description: "CoreDNS crash-loops; kwatch's probe of a " +
				"database fails on its name lookup while the pods " +
				"that call it run unready.",
			Root: "cluster-dns//cluster-dns", Tier: "page", MaxMessages: 3,
			MustNotBlame: []string{"node//n1", "node//n2",
				"external-endpoint//" + ordersDatabase,
				"deployment/orders/api"},
		},
		build: func(c *cluster) {
			buildDNSDownCallersUnready(c, lookalikeProbe)
		},
	}
}

// dnsDownCallersRefused is dnsDownCallersUnready with the API's readiness
// answering 503 instead of timing out: only the workload short of ready
// replicas points at the database, and it is held off the same way.
func dnsDownCallersRefused() scenario {
	s := dnsDownCallersUnready()
	s.expect.Name = "coredns-down-callers-refused"
	s.expect.Description = "CoreDNS crash-loops; kwatch's probe of a " +
		"database fails on its name lookup while the pods that call " +
		"it run unready, their readiness answering 503."
	s.build = func(c *cluster) {
		buildDNSDownCallersUnready(c, "Readiness probe failed: HTTP "+
			"probe failed with statuscode: 503")
	}
	return s
}

// dnsDownProbesOnly: kwatch's own DNS probe fails, and so does its
// lookup of the database the orders API calls. No app has failed yet:
// cluster DNS is the root, and the database is not blamed.
func dnsDownProbesOnly() scenario {
	return scenario{
		expect: expectation{
			Name: "dns-probe-fails-endpoint-lookup",
			Description: "kwatch's DNS probe fails, and its probe of a " +
				"database fails on the database's name lookup.",
			Root: "cluster-dns//cluster-dns", Tier: "page", MaxMessages: 2,
			MustNotBlame: []string{"node//n1",
				"external-endpoint//" + ordersDatabase},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			dependencyApp(c)
			db := inventory.CoreID(kube.KindExternalEndpoint, "",
				ordersDatabase)
			c.probe(kube.ClusterDNS, "")
			c.probe(db, "")
			c.after(time.Minute)
			for range 6 {
				c.probe(kube.ClusterDNS, dnsLookupTimeout)
				c.probe(db, dbLookupTimeout)
				c.after(30 * time.Second)
			}
		},
	}
}

// The lookups that time out while cluster DNS is down.
const (
	dnsLookupTimeout = "lookup kubernetes.default.svc.cluster.local on " +
		"10.96.0.10:53: read udp 10.244.1.7:41234->10.96.0.10:53: i/o " +
		"timeout"
	dbLookupTimeout = "dial tcp: lookup db.example.com on 10.96.0.10:53: " +
		"read udp 10.244.1.7:41234->10.96.0.10:53: i/o timeout"
)

func buildDNSDownCallersUnready(c *cluster, readiness string) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
	dns := c.deployment("kube-system", "coredns",
		"registry.k8s.io/coredns/coredns:v1.11.1", 2)
	c.list(dns.objects())
	c.list(dns.pod(0, "n1"), dns.pod(1, "n2"))
	api := dependencyApp(c)
	db := inventory.CoreID(kube.KindExternalEndpoint, "", ordersDatabase)
	c.probe(kube.ClusterDNS, "")
	c.probe(db, "")
	c.after(time.Minute)
	for restarts := int32(1); restarts <= 6; restarts++ {
		dnsCrash(c, dns, restarts)
		c.probe(db, dbLookupTimeout)
		if restarts >= 2 {
			unreadyOnLookup(c, api, readiness, restarts)
		}
		c.after(30 * time.Second)
	}
}

// dnsCrash crash-loops both CoreDNS replicas and fails kwatch's lookup.
func dnsCrash(c *cluster, dns *workload, restarts int32) {
	loop := "[FATAL] plugin/loop: Loop (127.0.0.1:53 -> :53) detected " +
		"for zone \".\""
	c.update(dns.pod(0, "n1", crashLoop(1, "Error", loop, restarts)),
		dns.pod(1, "n2", crashLoop(1, "Error", loop, restarts)))
	dns.setReady(0)
	c.update(dns.objects())
	c.probe(kube.ClusterDNS, dnsLookupTimeout)
}

// unreadyOnLookup turns both API replicas unready, their readiness
// checks failing with readiness.
func unreadyOnLookup(
	c *cluster, api *workload, readiness string, round int32,
) {
	for replica := range 2 {
		pod := api.pod(replica, "n1", notReady)
		c.update(pod)
		c.warn(c.warningEvent(pod, "Pod", "Unhealthy", readiness,
			"kubelet", round))
	}
	api.setReady(0)
	c.update(api.objects())
}
