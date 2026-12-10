package alertmanager

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestResolverFollowsTheOrder(t *testing.T) {
	r := NewResolver(shopModel())
	pod := inventory.CoreID(kube.KindPod, "shop", "api-1-a")
	dep := inventory.CoreID(kube.KindDeployment, "shop", "api")
	cases := []struct {
		name   string
		target Target
		object inventory.EntityID
		reason string
	}{
		{"pod beats workload", Target{Namespace: "shop", Pod: "api-1-a",
			Deployment: "api"}, pod, ""},
		{"unknown pod falls back to workload", Target{Namespace: "shop",
			Pod: "gone", Deployment: "api"}, dep, ""},
		{"unknown pod alone", Target{Namespace: "shop", Pod: "gone"},
			inventory.EntityID{}, ReasonPodGone},
		{"no labels", Target{}, inventory.EntityID{}, ReasonNoLabels},
		{"namespace only", Target{Namespace: "shop"},
			inventory.EntityID{}, ReasonNoLabels},
		{"missing workload", Target{Namespace: "shop", Deployment: "x"},
			inventory.EntityID{},
			"shop/x not found in the cluster kwatch watches."},
		{"node", Target{Node: "node-1"},
			inventory.CoreID(kube.KindNode, "", "node-1"), ""},
		{"statefulset label picks the statefulset",
			Target{Namespace: "shop", StatefulSet: "api"},
			inventory.CoreID(kube.KindStatefulSet, "shop", "api"), ""},
		{"deployment label wins over statefulset label",
			Target{Namespace: "shop", Deployment: "api",
				StatefulSet: "api"}, dep, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := r.Resolve(c.target)
			if got.Object != c.object || got.Reason != c.reason {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestResolverChainEndsAtTheWorkload(t *testing.T) {
	got := NewResolver(shopModel()).Resolve(
		Target{Namespace: "shop", Pod: "api-1-a"})
	if len(got.Chain) != 3 ||
		got.Chain[2] != inventory.CoreID(kube.KindDeployment, "shop", "api") {
		t.Fatalf("chain: %+v", got.Chain)
	}
}

func TestResolverServiceNamesItsWorkload(t *testing.T) {
	got := NewResolver(shopModel()).Resolve(
		Target{Namespace: "shop", Service: "api"})
	if got.Object.Kind != kube.KindService || len(got.Chain) != 2 ||
		got.Chain[1].Kind != kube.KindDeployment {
		t.Fatalf("service: %+v", got)
	}
}

func TestResolverDoesNotReadTheScrapeJobAsAKubernetesJob(t *testing.T) {
	target := NewLabels(nil).Extract(map[string]string{
		"namespace": "shop", "job": "kube-state-metrics"}, nil)
	if got := NewResolver(shopModel()).Resolve(target); got.Matched() {
		t.Fatalf("job label resolved: %+v", got)
	}
}
