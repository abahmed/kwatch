package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// netpolAcmeScenarios are failures that leave every pod Running and
// Ready: a policy that cuts one service from another, and a certificate
// issuer that refuses new orders.
func netpolAcmeScenarios() []scenario {
	return []scenario{netpolBlocksServicePort(), netpolLongOutage(),
		acmeRateLimited(),
		netpolSilentDNSBlocked()}
}

// netpolBlocksServicePort: the payments pods only admit ingress from the
// admin pods. The web pods, which call Service payments on 8080, log
// timeouts and refusals for twenty minutes. Every pod stays Running and
// Ready and no event is raised; the policy is the root.
func netpolBlocksServicePort() scenario {
	return scenario{
		expect: expectation{
			Name: "netpol-blocks-service-port",
			Description: "A NetworkPolicy on one service admits only " +
				"another caller; the real caller logs connection " +
				"timeouts while every pod stays Ready and no event " +
				"is raised.",
			Root: "networkpolicy/shop/payments-ingress", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/payments",
				"deployment/shop/web", "service/shop/payments",
				"node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) { buildNetpolBlocksService(c, 10) },
	}
}

// netpolLongOutage: the same blocked call for ninety minutes and more,
// longer than the hour of windows the sampler keeps. The policy stays
// the root and the incident stays open the whole time.
func netpolLongOutage() scenario {
	s := netpolBlocksServicePort()
	s.expect.Name = "netpol-blocks-service-port-long-outage"
	s.expect.Description = "A NetworkPolicy blocks a call and the " +
		"caller logs timeouts for ninety minutes, past the history the " +
		"sampler keeps."
	s.expect.Tail = duration(10 * time.Minute)
	s.build = func(c *cluster) { buildNetpolBlocksService(c, 50) }
	return s
}

func buildNetpolBlocksService(c *cluster, failing int) {
	c.list(c.node("n1", "zone-a"))
	payments := c.deployment("shop", "payments",
		"registry.example.com/payments:6", 2)
	c.list(payments.objects())
	payPods := []*corev1.Pod{payments.pod(0, "n1"), payments.pod(1, "n1")}
	service := clusterService(c, "shop", "payments", 8080)
	c.list(payPods[0], payPods[1], service,
		trafficSlice(c, "payments", payPods...))
	web := c.deployment("shop", "web", "registry.example.com/web:3", 2)
	configTemplate(web, func(spec *corev1.PodSpec) {
		spec.Containers[0].Env = []corev1.EnvVar{{
			Name: "PAYMENTS_URL", Value: "http://" + c.n("payments") +
				":8080"}}
	})
	c.list(web.objects())
	c.list(web.pod(0, "n1"), web.pod(1, "n1"))
	id := inventory.CoreID(kube.KindDeployment, "shop", web.deployment.Name)
	var sampled [][]string
	for range 3 {
		sampled = cleanWindow(c, id, sampled)
	}
	c.create(adminOnlyIngress(c, payments))
	c.after(20 * time.Second)
	line := "error: POST http://" + c.n("payments") + ":8080/charge: " +
		"dial tcp 10.96.22.7:8080: i/o timeout"
	for range failing {
		sampled = append(sampled, []string{"info: request received", line,
			"error: dial tcp 10.96.22.7:8080: connect: connection refused"})
		c.emit(kube.LogSampleObservation(id, c.now, sampled))
		c.after(2 * time.Minute)
	}
}

// adminOnlyIngress selects the workload's pods and admits ingress only
// from pods labelled app=admin.
func adminOnlyIngress(c *cluster, w *workload) *networkingv1.NetworkPolicy {
	tcp := corev1.ProtocolTCP
	port := intstr.FromInt32(8080)
	return &networkingv1.NetworkPolicy{
		ObjectMeta: clusterMeta(c, "shop", "payments-ingress", "netpol"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{
				MatchLabels: w.deployment.Spec.Template.Labels},
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{{
				From: []networkingv1.NetworkPolicyPeer{{
					PodSelector: &metav1.LabelSelector{
						MatchLabels: map[string]string{"app": "admin"}},
				}},
				Ports: []networkingv1.NetworkPolicyPort{
					{Protocol: &tcp, Port: &port}},
			}},
		},
	}
}

const acmeRateLimit = "The certificate request has failed to complete " +
	"and will be retried: Failed to wait for order resource " +
	"\"shop-tls-1-2819\" to become ready: order is in \"errored\" " +
	"state: Failed to create Order: 429 urn:ietf:params:acme:error:" +
	"rateLimited: Error creating new order :: too many certificates " +
	"(5) already issued for this exact set of identifiers in the last " +
	"168 hours: shop.example.com, retry after 2026-10-02 08:14:00 UTC"

// acmeRateLimited: three Certificates ask for shop.example.com at once
// and the issuer refuses with an ACME rateLimited error. Their Ready
// condition is False with that message; the Ingress keeps pointing at a
// TLS Secret that was never created. The pods are healthy.
func acmeRateLimited() scenario {
	return scenario{
		expect: expectation{
			Name: "acme-rate-limited-certificates",
			Description: "Several Certificates request the same domain " +
				"and the ACME server answers rateLimited; the " +
				"Ingress's TLS Secret stays missing.",
			Root: "certificate.cert-manager.io/shop/shop-tls-1",
			Tier: "notify", MaxMessages: 2, OtherRoots: []string{
				"certificate.cert-manager.io/shop/shop-tls-2",
				"certificate.cert-manager.io/shop/shop-tls-3"},
			MustNotBlame: []string{"deployment/shop/service-a",
				"node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: buildAcmeRateLimited,
	}
}

func buildAcmeRateLimited(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	web := c.deployment("shop", "service-a",
		"registry.example.com/service-a:9", 2)
	c.list(web.objects())
	c.list(web.pod(0, "n1"), web.pod(1, "n1"))
	c.list(clusterService(c, "shop", "service-a", 8080),
		trafficSlice(c, "service-a", web.pod(0, "n1"), web.pod(1, "n1")))
	c.list(trafficIngress(c, "service-a", "shop-tls"))
	c.after(2 * time.Minute)
	since := c.now
	for n := range 6 {
		for _, name := range []string{"shop-tls-1", "shop-tls-2",
			"shop-tls-3"} {
			cert := acmeCertificate(c, name)
			clusterCondition(cert, "Ready", "False", "Failed",
				acmeRateLimit, since)
			c.update(cert)
		}
		c.after(time.Duration(n+1) * 45 * time.Second)
	}
}

func acmeCertificate(c *cluster, name string) *unstructured.Unstructured {
	meta := clusterMeta(c, "shop", name, "cert")
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "cert-manager.io/v1", "kind": "Certificate",
		"spec": map[string]any{
			"secretName": c.n("shop-tls"),
			"dnsNames":   []any{"shop.example.com"},
			"issuerRef":  map[string]any{"name": "letsencrypt"},
		},
	}}
	u.SetName(meta.Name)
	u.SetNamespace(meta.Namespace)
	u.SetUID(meta.UID)
	u.SetGeneration(1)
	return u
}

// netpolSilentDNSBlocked: an egress policy on checkout admits only pods of
// its own namespace, with no rule to CoreDNS in kube-system. The pods
// stay Running and Ready with no restarts; only their log shows lookups
// of cart and payment timing out. The policy is the root.
func netpolSilentDNSBlocked() scenario {
	return scenario{
		expect: expectation{
			Name: "netpol-silent-dns-blocked",
			Description: "An egress NetworkPolicy allows only its own " +
				"namespace, so checkout cannot reach CoreDNS; its pods " +
				"stay Ready and only the log shows lookup timeouts.",
			Root: "networkpolicy/orders/own-namespace-only",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"cluster-dns//cluster-dns",
				"deployment/kube-system/coredns",
				"deployment/orders/checkout", "node//n1", "node//n2"},
			Tail: duration(10 * time.Minute),
		},
		build: buildSilentDNSBlocked,
	}
}

func buildSilentDNSBlocked(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	dns := c.deployment("kube-system", "coredns",
		"registry.k8s.io/coredns/coredns:v1.11.1", 2)
	checkout := c.deployment("orders", "checkout",
		"registry.example.com/checkout:3.0", 2)
	for _, w := range []*workload{dns, checkout} {
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	}
	c.probe(kube.ClusterDNS, "")
	id := inventory.CoreID(kube.KindDeployment, "orders",
		checkout.deployment.Name)
	var sampled [][]string
	for range 3 {
		sampled = cleanWindow(c, id, sampled)
	}
	c.create(&networkingv1.NetworkPolicy{
		ObjectMeta: clusterMeta(c, "orders", "own-namespace-only", "netpol"),
		Spec: networkingv1.NetworkPolicySpec{
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeEgress},
			Egress: []networkingv1.NetworkPolicyEgressRule{{
				To: []networkingv1.NetworkPolicyPeer{{
					PodSelector: &metav1.LabelSelector{}}},
			}},
		},
	})
	c.after(20 * time.Second)
	for range 10 {
		sampled = append(sampled, []string{"info: order accepted",
			"error: dial tcp: lookup cart.shop.svc.cluster.local on " +
				"10.96.0.10:53: read udp 10.244.1.9:52114->10.96.0.10:53: " +
				"i/o timeout",
			"error: dial tcp: lookup payment.shop.svc.cluster.local on " +
				"10.96.0.10:53: i/o timeout"})
		c.emit(kube.LogSampleObservation(id, c.now, sampled))
		c.probe(kube.ClusterDNS, "")
		c.after(2 * time.Minute)
	}
}

// cleanWindow samples one window with no failing call and moves on.
func cleanWindow(c *cluster, id inventory.EntityID, sampled [][]string,
) [][]string {
	sampled = append(sampled, []string{"info: request received"})
	c.emit(kube.LogSampleObservation(id, c.now, sampled))
	c.after(2 * time.Minute)
	return sampled
}
