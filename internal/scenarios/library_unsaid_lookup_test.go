package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// unsaidLookupScenarios are seen on a real cluster: a small client words
// a missing name and a silent DNS server alike ("bad address"), so what
// changed around it tells which of them it is. In both, api restarted
// once as it started, before db was up, and then ran well.
func unsaidLookupScenarios() []scenario {
	return []scenario{unsaidLookupServiceDeleted(),
		unsaidLookupPolicyBlocksDNS()}
}

func unsaidLookupServiceDeleted() scenario {
	return scenario{
		expect: g2Exp("unsaid-lookup-service-deleted",
			"The Service of db is deleted; its caller crashes with \"bad "+
				"address\", which does not say that the name is gone.",
			"service/shop/db", "notify", "deployment/shop/api",
			"deployment/shop/db", "deployment/kube-system/coredns",
			"node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			buildUnsaidLookup(c, func(service *corev1.Service) {
				c.remove(service)
			})
		},
	}
}

func unsaidLookupPolicyBlocksDNS() scenario {
	return scenario{
		expect: g2Exp("unsaid-lookup-policy-blocks-dns",
			"A new egress policy lets api reach db only, not the cluster "+
				"DNS; it crashes with \"bad address\".",
			"networkpolicy/shop/api-egress", "notify",
			"deployment/shop/api", "deployment/shop/db", "service/shop/db",
			"deployment/kube-system/coredns", "node//n1").
			tail(10 * time.Minute),
		build: func(c *cluster) {
			buildUnsaidLookup(c, func(*corev1.Service) {
				c.create(onlyToDB(c))
			})
		},
	}
}

// buildUnsaidLookup runs api and db well, breaks something, and has api
// crash on its next lookup.
func buildUnsaidLookup(c *cluster, breaks func(*corev1.Service)) {
	c.list(c.node("n1", "zone-a"))
	c.list(&corev1.Namespace{ObjectMeta: c.meta("", "shop")},
		&corev1.Namespace{ObjectMeta: c.meta("", "kube-system")})
	dns := c.deployment("kube-system", "coredns",
		"registry.k8s.io/coredns/coredns:v1.11.1", 1)
	dnsService := clusterService(c, "kube-system", "kube-dns", 53)
	dnsService.Spec.Selector = map[string]string{"app": c.n("coredns")}
	db := c.deployment("shop", "db", "registry.example.com/db:1", 1)
	api := c.deployment("shop", "api", "registry.example.com/api:1", 1)
	service := clusterService(c, "shop", "db", 8080)
	for _, w := range []*workload{dns, db} {
		c.list(w.objects())
		c.list(w.pod(0, "n1"))
	}
	c.list(service, dnsService,
		clusterSlice(c, "kube-system", "kube-dns", dns.pod(0, "n1")),
		clusterSlice(c, "shop", "db", db.pod(0, "n1")))
	// api is as new as in the first run of a test: its own creation is
	// inside the window that a cause is looked for in.
	c.after(time.Second)
	c.create(api.objects())
	c.create(api.pod(0, "n1", startedNow))
	line := "wget: bad address '" + c.n("db") + ":8080'"
	c.after(time.Second)
	c.update(api.pod(0, "n1", crashLoop(1, "Error", line, 1)))
	c.after(time.Second)
	c.update(api.pod(0, "n1", gap2Restarted(1)))
	c.after(100 * time.Second)
	breaks(service)
	for i := int32(2); i <= 7; i++ {
		c.after(10 * time.Second)
		c.update(api.pod(0, "n1", crashLoop(1, "Error", line, i)))
		api.setReady(0)
		c.update(api.objects())
		c.after(30 * time.Second)
	}
}

// onlyToDB is an egress policy of api that names db and forgets the DNS.
func onlyToDB(c *cluster) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: clusterMeta(c, "shop", "api-egress", "netpol"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{
				MatchLabels: map[string]string{"app": c.n("api")}},
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeEgress},
			Egress: []networkingv1.NetworkPolicyEgressRule{{
				To: []networkingv1.NetworkPolicyPeer{{
					PodSelector: &metav1.LabelSelector{
						MatchLabels: map[string]string{"app": c.n("db")}}}},
			}},
		},
	}
}
