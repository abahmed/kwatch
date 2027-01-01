package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// probePortReadyBefore: api serves on 8080, which it declares, and
// answers its readiness probe on an admin port, 8081, which it does not.
// Both replicas are ready through 8081 for half an hour; then one
// replica's probe is refused while the other stays ready on the same
// port with the same template. The probe's port is not why: nothing
// is known to be.
func probePortReadyBefore() scenario {
	return scenario{
		expect: expectation{
			Name: "probe-undeclared-port-ready-before",
			Description: "Both replicas are ready through an undeclared " +
				"probe port for half an hour; then one replica's probe " +
				"is refused while the other stays ready.",
			Root: rootUnknown, Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: buildProbePortReadyBefore,
	}
}

func buildProbePortReadyBefore(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "api", "registry.example.com/api:5", 2)
	configTemplate(w, func(spec *corev1.PodSpec) {
		ctr := &spec.Containers[0]
		ctr.Ports = []corev1.ContainerPort{{ContainerPort: 8080}}
		ctr.ReadinessProbe = &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{
				HTTPGet: &corev1.HTTPGetAction{Path: "/healthz",
					Port: intstr.FromInt32(8081)}}}
	})
	c.list(w.objects())
	c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	c.after(30 * time.Minute)
	c.update(w.pod(0, "n1", notReady))
	w.setReady(1)
	c.update(w.objects())
	for range 8 {
		c.after(time.Minute)
		pod := last(c, w.pod(0, "n1"))
		ev := c.warningEvent(pod, "Pod", "Unhealthy",
			"Readiness probe failed: Get \"http://10.244.0.9:"+
				"8081/healthz\": dial tcp 10.244.0.9:8081: "+
				"connect: connection refused", "kubelet", 5)
		ev.InvolvedObject.FieldPath = "spec.containers{app}"
		c.warn(ev)
	}
}

// resolverIsClusterDNS: app-a sets dnsPolicy None only to tune ndots;
// its name server is the cluster DNS Service's address. After half an
// hour it crashes because its database does not answer. Its pods do ask
// the cluster DNS: their resolver is not the cause.
func resolverIsClusterDNS() scenario {
	return scenario{
		expect: expectation{
			Name: "own-dns-config-names-cluster-dns",
			Description: "A Deployment with dnsPolicy None whose name " +
				"server is the cluster DNS Service crashes on a " +
				"database link failure after half an hour.",
			Root: "deployment/shop/app-a", Tier: "notify",
			MaxMessages: 3,
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			dns := c.deployment("kube-system", "coredns",
				"registry.k8s.io/coredns/coredns:v1.11.1", 2)
			c.list(dns.objects())
			c.list(dns.pod(0, "n1"), dns.pod(1, "n2"))
			svc := clusterService(c, "kube-system", "kube-dns", 53)
			svc.Spec.ClusterIP = "10.96.0.10"
			svc.Spec.Selector = map[string]string{"app": "coredns"}
			c.list(svc)
			buildResolverFailsLater(c, "10.96.0.10")
		},
	}
}

// ownResolverDatabaseFailsLater: app-a asks a name server outside the
// cluster and runs with it for half an hour. Then it crashes because
// its database does not answer. Its failure did not begin with its
// pods or with its settings, which it ran with: the resolver is not
// why.
func ownResolverDatabaseFailsLater() scenario {
	return scenario{
		expect: expectation{
			Name: "own-dns-config-database-fails-later",
			Description: "A Deployment with dnsPolicy None and an " +
				"outside name server runs for half an hour, then " +
				"crashes on a database link failure.",
			Root: "deployment/shop/app-a", Tier: "notify",
			MaxMessages: 3,
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			buildResolverFailsLater(c, "192.0.2.53")
		},
	}
}

// buildResolverFailsLater runs app-a with dnsPolicy None and server as
// its name server for half an hour, then crashes it on a database link
// failure.
func buildResolverFailsLater(c *cluster, server string) {
	w := c.deployment("shop", "app-a", "registry.example.com/app-a:7", 2)
	two := "2"
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.DNSPolicy = corev1.DNSNone
		spec.DNSConfig = &corev1.PodDNSConfig{
			Nameservers: []string{server},
			Searches: []string{"shop.svc.cluster.local",
				"svc.cluster.local", "cluster.local"},
			Options: []corev1.PodDNSConfigOption{{Name: "ndots",
				Value: &two}},
		}
	})
	c.list(w.objects())
	c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	c.after(30 * time.Minute)
	message := "com.mysql.cj.jdbc.exceptions.CommunicationsException: " +
		"Communications link failure"
	for restarts := int32(1); restarts <= 6; restarts++ {
		c.update(w.pod(0, "n1", crashLoop(1, "Error", message, restarts)),
			w.pod(1, "n2", crashLoop(1, "Error", message, restarts)))
		w.setReady(0)
		c.update(w.objects())
		c.after(time.Minute)
	}
}

// registryRefusesOneRepository: the replicas of one workload on a new
// node get 403 for its repository, while two other workloads' replicas
// on the same node pull other repositories from the same registry with
// the same (no) login and run. The registry serves those credentials;
// what it refuses is one repository.
func registryRefusesOneRepository() scenario {
	return scenario{
		expect: expectation{
			Name: "registry-refuses-one-repository",
			Description: "Two replicas on a new node are refused one " +
				"repository with 403 while replicas of two other " +
				"workloads pull from the same registry on that node.",
			Root: rootUnknown, Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{"registry//" + clusterRegistry,
				"node//n3"},
		},
		build: func(c *cluster) {
			buildRegistryRefusesRepository(c, true)
		},
	}
}

// registryRefusesOneImage: the replicas of one workload on a new node
// are refused its one image with 401; no other workload pulls from the
// registry. Two replicas of one image cannot tell a registry that
// refuses everyone from a repository that refuses this login.
func registryRefusesOneImage() scenario {
	return scenario{
		expect: expectation{
			Name: "registry-refuses-one-image-two-replicas",
			Description: "Two replicas of one workload on a new node " +
				"are refused its one image with 401; nothing else " +
				"pulls from the registry.",
			Root: rootUnknown, Tier: "notify",
			MaxMessages: 3,
			MustNotBlame: []string{"registry//" + clusterRegistry,
				"node//n3"},
		},
		build: func(c *cluster) {
			buildRegistryRefusesRepository(c, false)
		},
	}
}

// buildRegistryRefusesRepository scales report-api onto a new node,
// where its pulls are refused; with others, two more workloads of the
// same registry scale there too and start.
func buildRegistryRefusesRepository(c *cluster, others bool) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	refused := c.deployment("shop", "report-api",
		clusterRegistry+"/analytics/report-api:4.2", 2)
	apps := []*workload{refused}
	answer := "unexpected status from HEAD request to https://" +
		clusterRegistry + "/v2/analytics/report-api/manifests/4.2: "
	if others {
		apps = append(apps,
			c.deployment("shop", "api", clusterRegistry+"/shop/api:4.2", 2),
			c.deployment("shop", "worker",
				clusterRegistry+"/shop/worker:4.2", 2))
		answer += "403 Forbidden"
	} else {
		answer += "401 Unauthorized"
	}
	for _, w := range apps {
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	}
	c.after(time.Minute)
	c.create(c.node("n3", "zone-a"))
	for _, w := range apps {
		setReplicas(w, 4)
		w.setReady(2)
		c.update(w.objects())
	}
	for _, w := range apps[1:] {
		c.update(w.pod(2, "n3", startedNow), w.pod(3, "n3", startedNow))
		w.setReady(4)
		c.update(w.objects())
	}
	for n := range 8 {
		clusterPullFailure(c, refused, 2, "n3", n, answer)
		clusterPullFailure(c, refused, 3, "n3", n, answer)
		c.after(40 * time.Second)
	}
}
