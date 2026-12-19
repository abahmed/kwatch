package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// behindModel is a Deployment with a ReplicaSet, a pod and a container,
// a Service that selects the pod, and an IngressRoute and an Ingress
// that lead to the Service.
func behindModel(t *testing.T) *inventory.Model {
	t.Helper()
	m, _, _ := reachModel(t, 3, 3)
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "checkout")
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", "checkout-7")
	pod := inventory.CoreID(kube.KindPod, "shop", "checkout-7-a")
	container := inventory.CoreID(kube.KindContainer, "shop",
		"checkout-7-a/app")
	service := inventory.CoreID(kube.KindService, "shop", "checkout")
	route := inventory.NewEntityID("traefik.io", kube.KindIngressRoute,
		"shop", "web")
	apply := func(o inventory.Observation) {
		o.Source, o.At = "test", reachAt
		_, err := m.Apply(o)
		require.NoError(t, err)
	}
	for _, id := range []inventory.EntityID{deploy, rs, pod, container} {
		apply(inventory.Observation{Kind: inventory.Observed, Entity: id})
	}
	apply(inventory.Observation{Kind: inventory.Related, Entity: rs,
		Relation: inventory.OwnedBy,
		Targets:  []inventory.EntityID{deploy}})
	apply(inventory.Observation{Kind: inventory.Related, Entity: pod,
		Relation: inventory.OwnedBy, Targets: []inventory.EntityID{rs}})
	apply(inventory.Observation{Kind: inventory.Related, Entity: container,
		Relation: inventory.PartOf, Targets: []inventory.EntityID{pod}})
	apply(inventory.Observation{Kind: inventory.Observed, Entity: service,
		Attributes: map[string]inventory.Value{
			kube.AttrSelector: inventory.Text("app=checkout")}})
	apply(inventory.Observation{Kind: inventory.Observed, Entity: pod,
		Attributes: map[string]inventory.Value{
			kube.AttrLabels: inventory.Text("app=checkout")}})
	apply(inventory.Observation{Kind: inventory.Observed, Entity: route,
		Attributes: map[string]inventory.Value{
			kube.AttrPublicAddresses: inventory.Text(
				"\tapi.example.com\t/v2\tcheckout\t")}})
	return m
}

func TestReachOfFollowsThePodsBehindAService(t *testing.T) {
	m := behindModel(t)
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "checkout")
	pod := inventory.CoreID(kube.KindPod, "shop", "checkout-7-a")
	container := inventory.CoreID(kube.KindContainer, "shop",
		"checkout-7-a/app")
	other := inventory.CoreID(kube.KindDeployment, "shop", "cart")
	tests := []struct {
		name string
		p    incident.Incident
		want []string
	}{
		{"root workload", incident.Incident{Root: deploy},
			[]string{"shop.example.com/checkout", "api.example.com/v2",
				"shop.example.com"}},
		{"root pod", incident.Incident{Root: pod},
			[]string{"shop.example.com/checkout", "api.example.com/v2",
				"shop.example.com"}},
		{"root container", incident.Incident{Root: container},
			[]string{"shop.example.com/checkout", "api.example.com/v2",
				"shop.example.com"}},
		{"member pod", incident.Incident{Root: other,
			Members: map[detection.Key]detection.Finding{
				{}: {Entity: pod}}},
			[]string{"shop.example.com/checkout", "api.example.com/v2",
				"shop.example.com"}},
		{"workload behind no Service", incident.Incident{Root: other},
			nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, r := range reachOf(m, tc.p) {
				got = append(got, r.Address())
			}
			assert.ElementsMatch(t, tc.want, got)
		})
	}
}

func TestReachOfNamesTheSourceOfEachAddress(t *testing.T) {
	m := behindModel(t)
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "checkout")

	got := reachOf(m, incident.Incident{Root: deploy})

	sources := map[string]string{}
	for _, r := range got {
		sources[r.Address()] = string(r.Source.Kind) + "/" + r.Source.Name
	}
	assert.Equal(t, "ingressroute/web", sources["api.example.com/v2"])
	assert.Equal(t, "ingress/storefront", sources["shop.example.com"])
}
