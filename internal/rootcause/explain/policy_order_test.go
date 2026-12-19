package explain

import (
	"testing"

	networkingv1 "k8s.io/api/networking/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

var denyIngress = networkingv1.NetworkPolicySpec{
	PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
}

// timingOutPods is an api in shop whose pods time out on a call no
// stored call edge names: only the policies selecting them are hops.
func timingOutPods(f *fixture) []inventory.EntityID {
	api := f.workload("shop", "api", 2)
	for _, pod := range api {
		f.failError(containerOf(pod), "CrashLoop", timedOutDB)
	}
	return api
}

// selectingPolicy adds an egress or ingress policy of shop named name
// that selects pods.
func selectingPolicy(f *fixture, name string,
	spec networkingv1.NetworkPolicySpec, pods []inventory.EntityID,
) inventory.EntityID {
	policy := addPolicy(f, "shop", name, spec)
	for _, pod := range pods {
		f.links[policy] = append(f.links[policy],
			Link{Type: inventory.Selects, To: pod})
	}
	return policy
}

// A policy created while an unchanged one already isolated the pods'
// egress can only allow more: it is not what cut the call.
func TestPolicyAddedAfterEgressIsolationIsNotTheRoot(t *testing.T) {
	f := newFixture(t)
	api := timingOutPods(f)
	selectingPolicy(f, "allow-cache", denyEgress, api)
	added := selectingPolicy(f, "allow-dns", denyEgress, api)
	f.change(added, 1)

	if weighed(f.explain(), added) {
		t.Fatalf("weighed a policy that only added traffic: %v", added)
	}
}

// The first policy to isolate egress is still the root when the other
// one only isolates ingress.
func TestPolicyIsolatingANewDirectionIsTheRoot(t *testing.T) {
	f := newFixture(t)
	api := timingOutPods(f)
	selectingPolicy(f, "ingress-only", denyIngress, api)
	policy := selectingPolicy(f, "deny-all", denyEgress, api)
	f.change(policy, 1)

	requireRoot(t, f, containerOf(api[0]), policy.String())
}

// An earlier policy edited inside the history may have narrowed what
// it allows: the policy created later stays a candidate.
func TestPolicyAddedAfterAnEditedOneIsStillWeighed(t *testing.T) {
	f := newFixture(t)
	api := timingOutPods(f)
	edited := selectingPolicy(f, "allow-cache", denyEgress, api)
	added := selectingPolicy(f, "allow-dns", denyEgress, api)
	f.change(edited, 0, "spec.egress")
	f.change(added, 1)

	if !weighed(f.explain(), added) {
		t.Fatalf("%v was not weighed", added)
	}
}

// A later policy edited after its creation may have been narrowed
// itself: it stays a candidate beside a standing one.
func TestPolicyEditedAfterItsCreationIsStillWeighed(t *testing.T) {
	f := newFixture(t)
	api := timingOutPods(f)
	selectingPolicy(f, "allow-cache", denyEgress, api)
	added := selectingPolicy(f, "allow-dns", denyEgress, api)
	f.change(added, 0)
	f.change(added, 1, "spec.egress")

	if !weighed(f.explain(), added) {
		t.Fatalf("%v was not weighed", added)
	}
}

// weighed reports whether root is a stated cause or an alternative.
func weighed(e Explanation, root inventory.EntityID) bool {
	for _, area := range e.Areas {
		for _, c := range append(area.Causes, area.Alternatives...) {
			if c.Root == root {
				return true
			}
		}
	}
	return false
}
