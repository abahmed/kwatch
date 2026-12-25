package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// commandCallScenarios are callers whose only setting is an address in
// their command line, and that log a short name or none at all.
func commandCallScenarios() []scenario {
	return []scenario{
		commandCallScenario("command-address-policy-blocks-lookup",
			"A script calls a Service of another namespace; a new egress "+
				"policy leaves out the cluster DNS, so the name does not "+
				"resolve.", "networkpolicy/web/poller-egress",
			func(c *cluster, _ *workload) *networkingv1.NetworkPolicy {
				return pollerEgress(c)
			},
			func(c *cluster) string {
				return "GET " + c.n("ingest") + " failed: wget: bad address '" +
					c.n("ingest") + ".back.svc.cluster.local:8080'"
			}),
		commandCallScenario("command-address-policy-blocks-short-name",
			"A script calls a Service of another namespace, whose new "+
				"policy denies every caller; its log holds the short name "+
				"and a timeout.", "networkpolicy/back/deny-all",
			denyAllIngress,
			func(c *cluster) string {
				return "GET " + c.n("ingest") +
					" failed: wget: download timed out"
			}),
	}
}

func commandCallScenario(
	name, description, root string,
	policy func(*cluster, *workload) *networkingv1.NetworkPolicy,
	line func(*cluster) string,
) scenario {
	return scenario{
		expect: expectation{
			Name: name, Description: description, Root: root,
			Tier: "notify", MaxMessages: 1,
			MustNotBlame: []string{"deployment/back/ingest",
				"service/back/ingest", "deployment/web/poller",
				"deployment/kube-system/coredns", "node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) { buildCommandCall(c, policy, line(c)) },
	}
}

func buildCommandCall(
	c *cluster,
	policy func(*cluster, *workload) *networkingv1.NetworkPolicy,
	line string,
) {
	c.list(c.node("n1", "zone-a"))
	dns := c.deployment("kube-system", "coredns",
		"registry.k8s.io/coredns/coredns:v1.11.1", 1)
	ingest := c.deployment("back", "ingest",
		"registry.example.com/ingest:1", 1)
	poller := c.deployment("web", "poller", "busybox:1.37", 1)
	configTemplate(poller, func(spec *corev1.PodSpec) {
		spec.Containers[0].Command = []string{"sh", "-c",
			"while true; do wget -T 3 -qO- http://" + c.n("ingest") +
				".back.svc.cluster.local:8080/ || log; sleep 5; done"}
	})
	for _, w := range []*workload{dns, ingest, poller} {
		c.list(w.objects())
		c.list(w.pod(0, "n1"))
	}
	names := clusterService(c, "kube-system", "kube-dns", 53)
	names.Spec.Selector = dns.deployment.Spec.Template.Labels
	c.list(names, clusterSlice(c, "kube-system", "kube-dns",
		dns.pod(0, "n1")))
	c.list(clusterService(c, "back", "ingest", 8080),
		clusterSlice(c, "back", "ingest", ingest.pod(0, "n1")))
	id := inventory.CoreID(kube.KindDeployment, "web",
		poller.deployment.Name)
	var sampled [][]string
	for range 4 {
		sampled = cleanWindow(c, id, sampled)
	}
	c.create(policy(c, ingest))
	c.after(20 * time.Second)
	failingWindows(c, id, sampled, 8, line)
}

// pollerEgress lets the callers reach the namespace back and nothing
// else, the cluster DNS included.
func pollerEgress(c *cluster) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: clusterMeta(c, "web", "poller-egress", "netpol"),
		Spec: networkingv1.NetworkPolicySpec{
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeEgress},
			Egress: []networkingv1.NetworkPolicyEgressRule{{
				To: []networkingv1.NetworkPolicyPeer{{
					NamespaceSelector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							corev1.LabelMetadataName: "back"}},
				}},
			}},
		},
	}
}

func denyAllIngress(c *cluster, _ *workload) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: clusterMeta(c, "back", "deny-all", "netpol"),
		Spec: networkingv1.NetworkPolicySpec{
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress},
		},
	}
}
