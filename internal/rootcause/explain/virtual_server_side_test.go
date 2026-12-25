package explain

import (
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const deniedRedis = "redis://redis:6379: NOAUTH Authentication required"

func init() {
	pseudoModes = append(pseudoModes, ModeBackendSilent,
		ModeBackendConfigRejects, ModeLabelNotAllowed)
}

// serverSideRowCases are callers that fail because of what the other
// side of their call did, or of the labels a release gave them.
var serverSideRowCases = []rowCase{
	{row: RuleCalledServiceSilent, want: "deployment/shop/redis",
		build: func(f *fixture) inventory.EntityID {
			_, api, _ := redisFixture(f, 1, 1)
			f.change(inventory.CoreID(kube.KindDeployment, "shop", "redis"),
				1, "spec.template")
			failAPI(f, api, "dial tcp redis:6379: i/o timeout")
			return containerOf(api[0])
		}},
	{row: RuleCalledServiceConfigRejects, want: "secret/shop/redis-auth",
		build: func(f *fixture) inventory.EntityID {
			api, _ := passwordFixture(f, 1)
			return containerOf(api[0])
		}},
	{row: RuleReleaseDropsAllowedLabel, want: "deployment/shop/api",
		build: func(f *fixture) inventory.EntityID {
			api := droppedLabelFixture(f, "role=client")
			return containerOf(api[0])
		}},
}

// passwordFixture is a cache that loaded an edited password and callers
// that are denied. The cache's pod started started minutes after t0; the
// password was edited at t0.
func passwordFixture(
	f *fixture, started int,
) (api []inventory.EntityID, secret inventory.EntityID) {
	secret = inventory.CoreID(kube.KindSecret, "shop", "redis-auth")
	f.add(secret)
	_, api, cache := redisFixture(f, 1, 1)
	f.startedPod(cache[0], started, "secret/redis-auth", true)
	f.change(secret, 0, "data.password")
	failAPI(f, api, deniedRedis)
	return api, secret
}

// droppedLabelFixture is an API whose newest release has no role label,
// while the policy of data/db lets in role=client alone. The release
// before had the label before.
func droppedLabelFixture(f *fixture, before string) []inventory.EntityID {
	api := policyFixture(f)
	addPolicy(f, "data", "clients", networkingv1.NetworkPolicySpec{
		PolicyTypes: []networkingv1.PolicyType{
			networkingv1.PolicyTypeIngress},
		Ingress: []networkingv1.NetworkPolicyIngressRule{{
			From: []networkingv1.NetworkPolicyPeer{{
				NamespaceSelector: &metav1.LabelSelector{},
				PodSelector: &metav1.LabelSelector{
					MatchLabels: map[string]string{"role": "client"}}},
			}}}})
	deployment := inventory.CoreID(kube.KindDeployment, "shop", "api")
	old := inventory.CoreID(kube.KindReplicaSet, "shop", "api-0")
	f.observe(old, map[string]inventory.Value{
		kube.AttrCreated:        inventory.Time(t0.AddDate(0, 0, -1)),
		kube.AttrTemplateLabels: inventory.Text(before)})
	f.relate(old, inventory.OwnedBy, deployment)
	f.observe(inventory.CoreID(kube.KindReplicaSet, "shop", "api-1"),
		map[string]inventory.Value{kube.AttrCreated: inventory.Time(t0)})
	f.change(deployment, 1, "spec.template.metadata.labels.role")
	return api
}

func TestReleaseIsNotBlamedForAPortItsServiceNeverHad(t *testing.T) {
	f := newFixture(t)
	service, api, _ := redisFixture(f, 1, 1)
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: service,
		Attributes: map[string]inventory.Value{
			kube.AttrPorts: inventory.Text("6379/TCP->6379")}})
	redis := inventory.CoreID(kube.KindDeployment, "shop", "redis")
	f.change(redis, 1, "spec.template")
	failAPI(f, api, "dial tcp redis:6380: i/o timeout")

	c, ok := f.explain().CauseOf(containerOf(api[0]))

	if ok && c.Root == redis {
		t.Errorf("a wrong port of the caller blamed on %s (%s)", c.Root,
			c.Row)
	}
}

func TestPasswordEditIsNotBlamedBeforeTheServerLoadsIt(t *testing.T) {
	f := newFixture(t)
	api, secret := passwordFixture(f, -60)

	c, ok := f.explain().CauseOf(containerOf(api[0]))

	if ok && c.Root == secret {
		t.Fatalf("blamed %s, which the running server never read", secret)
	}
}

func TestReleaseIsNotBlamedForALabelItNeverHad(t *testing.T) {
	f := newFixture(t)
	api := droppedLabelFixture(f, "role=other")

	c, ok := f.explain().CauseOf(containerOf(api[0]))

	if ok && c.Row == RuleReleaseDropsAllowedLabel {
		t.Fatal("blamed the release, and the one before was blocked too")
	}
}
