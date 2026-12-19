package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

func toolObject(
	apiVersion, kind string, spec map[string]any,
) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": "db", "namespace": "shop"},
		"spec":     spec,
	}}
}

func TestToolObjectsProduceTheirSecret(t *testing.T) {
	tests := []struct {
		name string
		obj  *unstructured.Unstructured
		want string
	}{
		{"certificate", toolObject("cert-manager.io/v1", "Certificate",
			map[string]any{"secretName": "db-tls"}), "db-tls"},
		{"external secret with a target", toolObject(
			"external-secrets.io/v1beta1", "ExternalSecret",
			map[string]any{"target": map[string]any{"name": "db-creds"}}),
			"db-creds"},
		{"external secret without a target", toolObject(
			"external-secrets.io/v1", "ExternalSecret", map[string]any{}),
			"db"},
		{"sealed secret", toolObject("bitnami.com/v1alpha1", "SealedSecret",
			map[string]any{}), "db"},
		{"crossplane namespaced resource, name only", toolObject(
			"rds.aws.m.upbound.io/v1beta1", "Instance", map[string]any{
				"writeConnectionSecretToRef": map[string]any{
					"name": "db-conn"}}), "db-conn"},
		{"terraform writing its outputs", toolObject(
			"infra.contrib.fluxcd.io/v1alpha2", "Terraform",
			map[string]any{"writeOutputsToSecret": map[string]any{
				"name": "db-outputs"}}), "db-outputs"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gvk := tt.obj.GroupVersionKind()
			d, ok := NewUnstructuredSchema(
				gvk.Group, gvk.Kind).Describe(tt.obj)
			require.True(t, ok)
			assert.Equal(t, []inventory.EntityID{
				inventory.CoreID(KindSecret, "shop", tt.want)},
				d.Relations[inventory.Produces])
		})
	}
}

// A Terraform object that names no output Secret makes none: it is not
// linked to a Secret of its own name.
func TestTerraformWithoutOutputsMakesNothing(t *testing.T) {
	obj := toolObject("infra.contrib.fluxcd.io/v1alpha2", "Terraform",
		map[string]any{"path": "./db"})

	d, ok := NewUnstructuredSchema(
		"infra.contrib.fluxcd.io", "Terraform").Describe(obj)

	require.True(t, ok)
	assert.Empty(t, d.Relations[inventory.Produces])
}

// The watch keeps only part of a spec; the field that names the made
// Secret survives it even inside a map the filter drops.
func TestStatusTransformKeepsTheProductName(t *testing.T) {
	obj := toolObject("external-secrets.io/v1", "ExternalSecret",
		map[string]any{"target": map[string]any{"name": "db-creds",
			"template": map[string]any{"type": "Opaque"}}})

	out, err := statusTransform(obj)
	require.NoError(t, err)
	name, _, _ := unstructured.NestedString(
		out.(*unstructured.Unstructured).Object, "spec", "target", "name")
	assert.Equal(t, "db-creds", name)
}

// A Crossplane resource is matched by its spec, in any provider's group.
// One that names no Secret, or that is cluster-scoped and names no
// namespace for it, makes nothing.
func TestCrossplaneConnectionSecretNeedsANameAndANamespace(t *testing.T) {
	ref := func(name, namespace string) map[string]any {
		return map[string]any{"writeConnectionSecretToRef": map[string]any{
			"name": name, "namespace": namespace}}
	}
	tests := []struct {
		name      string
		namespace string
		spec      map[string]any
		want      []inventory.EntityID
	}{
		{"cluster-scoped, names its namespace", "", ref("conn", "apps"),
			[]inventory.EntityID{
				inventory.CoreID(KindSecret, "apps", "conn")}},
		{"cluster-scoped, no namespace", "", ref("conn", ""), nil},
		{"no connection secret", "shop", map[string]any{"forProvider": 1},
			nil},
		{"empty name", "shop", ref("", "apps"), nil},
		{"namespaced, own namespace", "shop", ref("conn", ""),
			[]inventory.EntityID{
				inventory.CoreID(KindSecret, "shop", "conn")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := toolObject("ec2.aws.upbound.io/v1beta1", "Instance",
				tt.spec)
			obj.SetNamespace(tt.namespace)

			d, ok := NewUnstructuredSchema(
				"ec2.aws.upbound.io", "Instance").Describe(obj)

			require.True(t, ok)
			assert.Equal(t, tt.want, d.Relations[inventory.Produces])
		})
	}
}

// The watch keeps only part of a spec; the reference survives it.
func TestStatusTransformKeepsTheConnectionSecretReference(t *testing.T) {
	obj := toolObject("ec2.aws.upbound.io/v1beta1", "Instance",
		map[string]any{"forProvider": map[string]any{"region": "x"},
			"writeConnectionSecretToRef": map[string]any{
				"name": "conn", "namespace": "apps"}})

	out, err := statusTransform(obj)
	require.NoError(t, err)
	d, ok := NewUnstructuredSchema(
		"ec2.aws.upbound.io", "Instance").Describe(out)

	require.True(t, ok)
	assert.Equal(t, []inventory.EntityID{
		inventory.CoreID(KindSecret, "apps", "conn")},
		d.Relations[inventory.Produces])
}

// A product whose spec names the made kind may make any kind it can
// name; one with a fixed kind makes only that one.
func TestProductMayMake(t *testing.T) {
	byspec := Product{Kind: "export", MakesAt: []string{"to", "kind"}}
	fixed := Product{Kind: "certificate", Makes: KindSecret}
	cases := []struct {
		p    Product
		kind inventory.Kind
		want bool
	}{
		{byspec, KindSecret, true},
		{byspec, KindConfigMap, true},
		{byspec, KindService, false},
		{fixed, KindSecret, true},
		{fixed, KindConfigMap, false},
		{Product{Kind: "x"}, "", false},
	}
	for _, c := range cases {
		if got := c.p.MayMake(c.kind); got != c.want {
			t.Errorf("%s.MayMake(%s) = %v, want %v", c.p.Kind, c.kind,
				got, c.want)
		}
	}
}
