package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The resource names the role grants are the ones the API server
// serves for the tools' kinds.
func TestPluralOfToolKinds(t *testing.T) {
	for kind, want := range map[inventory.Kind]string{
		"certificate":         "certificates",
		"clusterpolicy":       "clusterpolicies",
		"gitrepository":       "gitrepositories",
		"elasticsearch":       "elasticsearches",
		"httpproxy":           "httpproxies",
		"mongodbcommunity":    "mongodbcommunities",
		"ingressroutetcp":     "ingressroutetcps",
		"gateway":             "gateways",
		"podchaos":            "podchaos",
		"stresschaos":         "stresschaos",
		"plan":                "plans",
		"secretproviderclass": "secretproviderclasses",
	} {
		assert.Equal(t, want, pluralOf(kind), kind)
	}
}

// Every kind a tool's data reads is granted, health kinds included.
func TestToolResourcesListEveryReadKind(t *testing.T) {
	resources := ToolResources()
	for _, want := range []Resource{
		{Group: "cert-manager.io", Name: "certificates"},
		{Group: "elasticsearch.k8s.elastic.co", Name: "elasticsearches"},
		{Group: "postgresql.cnpg.io", Name: "clusters"},
		{Group: "policies.kyverno.io", Name: "validatingpolicies"},
		{Group: "chaos-mesh.org", Name: "podchaos"},
		{Group: "chaos-mesh.org", Name: "networkchaos"},
		{Group: "upgrade.cattle.io", Name: "plans"},
		{Group: "secrets-store.csi.x-k8s.io",
			Name: "secretproviderclasses"},
	} {
		assert.Contains(t, resources, want)
	}
	// A product that fits any group names no resource of its own.
	for _, r := range resources {
		assert.NotEmpty(t, r.Name)
		assert.NotEqual(t, "pkg.crossplane.io", r.Group)
	}
}
