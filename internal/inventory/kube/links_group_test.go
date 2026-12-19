package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A reference that names a kind and no group, in an object of the tool
// that owns the kind, is read in the tool's group: the group a user
// leaves out is the tool's own. The group-less target is never stored.
func TestUseLinksResolveTheGroupOfAToolKind(t *testing.T) {
	tt := []struct {
		name, group, kind string
		ref               map[string]any
		want              inventory.EntityID
		named             bool
	}{
		{"cluster_issuer", "cert-manager.io", "Certificate", map[string]any{
			"name": "ca", "kind": "ClusterIssuer"},
			inventory.NewEntityID("cert-manager.io", "clusterissuer", "",
				"ca"), false},
		{"namespaced_issuer", "cert-manager.io", "Certificate",
			map[string]any{"name": "ca", "kind": "Issuer"},
			inventory.NewEntityID("cert-manager.io", "issuer",
				testNamespace, "ca"), false},
		{"cluster_store", "external-secrets.io", "ExternalSecret",
			map[string]any{"name": "vault", "kind": "ClusterSecretStore"},
			inventory.NewEntityID("external-secrets.io",
				"clustersecretstore", "", "vault"), false},
		{"empty_group_is_named", "cert-manager.io", "Certificate",
			map[string]any{"name": "ca", "kind": "ClusterIssuer",
				"group": ""},
			inventory.NewEntityID("", "clusterissuer", "", "ca"), true},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			obj := widget(map[string]any{"issuerRef": tc.ref})
			obj.Object["apiVersion"] = tc.group + "/v1"
			obj.Object["kind"] = tc.kind
			d, ok := kube.NewUnstructuredSchema(tc.group, tc.kind).
				Describe(obj)
			require.True(t, ok)
			assert.Contains(t, d.Relations[inventory.References], tc.want)
			bare := inventory.NewEntityID("", tc.want.Kind,
				tc.want.Namespace, tc.want.Name)
			if !tc.named {
				assert.NotContains(t, d.Relations[inventory.References],
					bare, "a group left out is not stored as none")
			}
		})
	}
}

// An object of another group, or a kind no tool names, keeps the group
// its reference gives: none.
func TestUseLinksKeepAGrouplessTargetOutsideTheTool(t *testing.T) {
	tt := []struct {
		name string
		ref  map[string]any
		want inventory.EntityID
	}{
		{"issuer_of_another_group", map[string]any{
			"name": "ca", "kind": "ClusterIssuer"},
			inventory.NewEntityID("", "clusterissuer", "", "ca")},
		{"unknown_kind", map[string]any{"name": "x", "kind": "Gadget"},
			inventory.NewEntityID("", "gadget", testNamespace, "x")},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			d, ok := widgetSchema().Describe(widget(map[string]any{
				"issuerRef": tc.ref}))
			require.True(t, ok)
			assert.Equal(t, []inventory.EntityID{tc.want},
				d.Relations[inventory.References])
		})
	}
}
