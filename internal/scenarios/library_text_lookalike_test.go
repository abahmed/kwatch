package scenarios

import (
	"fmt"
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// textLookalikeScenarios are errors whose words look like those of a
// shared service without being its error: an application's own
// "lookup" that timed out on a database, a pod whose name holds the
// word "webhook" refused by a quota.
func textLookalikeScenarios() []scenario {
	return []scenario{
		lookupWordNotDNS("lookup-word-read-timeout-not-dns",
			"session lookup failed: read tcp 10.244.1.5:51234->"+
				"10.100.12.7:6379: i/o timeout",
			"token lookup failed: read tcp 10.244.2.9:40112->"+
				"10.100.12.7:6379: i/o timeout"),
		lookupWordNotDNS("lookup-word-directory-timeout-not-dns",
			"user lookup in ldap failed: LDAP Result Code 200 "+
				"\"Network Error\": i/o timeout",
			"group lookup in ldap failed: LDAP Result Code 200 "+
				"\"Network Error\": i/o timeout"),
		lookupWordNotDNS("lookup-word-plain-timeout-not-dns",
			"session lookup failed: i/o timeout",
			"token lookup failed: i/o timeout"),
		lookupWordNotDNS("fetch-word-read-timeout-not-dns",
			"session fetch failed: read tcp 10.244.1.5:51234->"+
				"10.100.12.7:6379: i/o timeout",
			"token fetch failed: read tcp 10.244.2.9:40112->"+
				"10.100.12.7:6379: i/o timeout"),
		quotaBesideWebhookOutage("quota-refuses-pod-named-webhook",
			"event-webhook"),
		quotaBesideWebhookOutage("quota-refuses-pod-beside-webhook-outage",
			"event-receiver"),
	}
}

// lookupWordNotDNS: the replicas of two workloads time out on a
// database they call by its address, and their own log line says
// "lookup". The cluster DNS is healthy and its probe answers: nothing
// failed to resolve, so the cluster DNS is not the cause.
func lookupWordNotDNS(name, msgA, msgB string) scenario {
	return scenario{
		expect: expectation{
			Name: name,
			Description: "Two workloads time out on a database they call " +
				"by address while the cluster DNS answers.",
			Root: rootUnknown, Tier: "notify", MaxMessages: 4,
			MustNotBlame: []string{"cluster-dns//cluster-dns",
				"deployment/kube-system/coredns", "node//n1", "node//n2"},
		},
		build: func(c *cluster) { buildLookupWordNotDNS(c, msgA, msgB) },
	}
}

func buildLookupWordNotDNS(c *cluster, msgA, msgB string) {
	checkout := advDNSCast(c, nil)
	other := c.deployment("backend", "service-b",
		"registry.example.com/service-b:2.1", 2)
	c.list(other.objects())
	c.list(other.pod(0, "n1"), other.pod(1, "n2"))
	c.after(time.Minute)
	for restarts := int32(1); restarts <= 6; restarts++ {
		c.probe(kube.ClusterDNS, "")
		c.update(checkout.pod(0, "n1", crashLoop(1, "Error",
			msgA, restarts)), checkout.pod(1, "n2",
			crashLoop(1, "Error", msgA, restarts)))
		c.update(other.pod(0, "n1", crashLoop(1, "Error",
			msgB, restarts)), other.pod(1, "n2",
			crashLoop(1, "Error", msgB, restarts)))
		checkout.setReady(0)
		other.setReady(0)
		c.update(checkout.objects())
		c.update(other.objects())
		c.after(time.Minute)
	}
}

// quotaBesideWebhookOutage: the policy webhook loses its endpoints, its
// own incident. Apart from it, a workload named name scales up into its
// namespace's used-up quota: the API server's refusal names the quota,
// and the webhook was never called. The quota is that refusal's cause,
// whatever words the pod's name holds.
func quotaBesideWebhookOutage(name, workload string) scenario {
	return scenario{
		expect: expectation{
			Name: name,
			Description: "A webhook loses its endpoints while a workload " +
				"elsewhere scales into a used-up quota.",
			Root: "validatingwebhookconfiguration//policy-validator",
			OtherRoots: []string{
				"resourcequota/analytics/compute-quota"},
			Tier: "page", MaxMessages: 4,
		},
		build: func(c *cluster) { buildQuotaBesideWebhook(c, workload) },
	}
}

func buildQuotaBesideWebhook(c *cluster, name string) {
	buildClusterWebhook(c)
	w := c.deployment("analytics", name, "registry.example.com/hook:4.0", 4)
	c.list(w.objects())
	for i := range 4 {
		c.list(w.pod(i, "n1"))
	}
	c.list(clusterQuota(c, "4", "4"))
	c.after(time.Minute)
	setReplicas(w, 8)
	w.setReady(4)
	c.update(w.objects())
	for n := int32(1); n <= 5; n++ {
		message := fmt.Sprintf("Error creating: pods \"%s-%c\" is "+
			"forbidden: exceeded quota: %s, requested: requests.cpu="+
			"1, used: requests.cpu=4, limited: requests.cpu=4",
			w.replicaSet.Name, 'e'+rune(n), c.n("compute-quota"))
		c.warn(c.warningEvent(w.replicaSet, "ReplicaSet", "FailedCreate",
			message, "replicaset-controller", n*4))
		c.after(time.Minute)
	}
}
