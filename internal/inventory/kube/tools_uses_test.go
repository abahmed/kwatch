package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestToolObjectsReferenceWhatTheyDependOn(t *testing.T) {
	const sources = "source.toolkit.fluxcd.io"
	tests := []struct {
		name string
		obj  *unstructured.Unstructured
		want []inventory.EntityID
	}{
		{"certificate with the default issuer kind", toolObject(
			"cert-manager.io/v1", "Certificate", map[string]any{
				"issuerRef": map[string]any{"name": "corp"}}),
			[]inventory.EntityID{inventory.NewEntityID(
				"cert-manager.io", "issuer", "shop", "corp")}},
		{"certificate with a cluster issuer", toolObject(
			"cert-manager.io/v1", "Certificate", map[string]any{
				"issuerRef": map[string]any{"name": "corp",
					"kind": "ClusterIssuer", "group": "cert-manager.io"}}),
			[]inventory.EntityID{inventory.NewEntityID(
				"cert-manager.io", "clusterissuer", "", "corp")}},
		{"certificate with an issuer kind the tool does not list",
			toolObject("cert-manager.io/v1", "Certificate", map[string]any{
				"issuerRef": map[string]any{"name": "ca",
					"kind": "Secret"}}), nil},
		{"certificate that names no issuer", toolObject(
			"cert-manager.io/v1", "Certificate", map[string]any{}), nil},
		{"external secret with a cluster store", toolObject(
			"external-secrets.io/v1", "ExternalSecret", map[string]any{
				"secretStoreRef": map[string]any{"name": "vault",
					"kind": "ClusterSecretStore"}}),
			[]inventory.EntityID{inventory.NewEntityID(
				"external-secrets.io", "clustersecretstore", "", "vault")}},
		{"external secret with the default store kind", toolObject(
			"external-secrets.io/v1", "ExternalSecret", map[string]any{
				"secretStoreRef": map[string]any{"name": "vault"}}),
			[]inventory.EntityID{inventory.NewEntityID(
				"external-secrets.io", "secretstore", "shop", "vault")}},
		{"external secret naming a kind that is no store", toolObject(
			"external-secrets.io/v1", "ExternalSecret", map[string]any{
				"secretStoreRef": map[string]any{"name": "x",
					"kind": "Secret"}}), nil},
		{"kustomization with a source in its namespace", toolObject(
			"kustomize.toolkit.fluxcd.io/v1", "Kustomization",
			map[string]any{"sourceRef": map[string]any{
				"kind": "GitRepository", "name": "apps"}}),
			[]inventory.EntityID{inventory.NewEntityID(
				sources, "gitrepository", "shop", "apps")}},
		{"kustomization with a source elsewhere", toolObject(
			"kustomize.toolkit.fluxcd.io/v1", "Kustomization",
			map[string]any{"sourceRef": map[string]any{
				"kind": "OCIRepository", "name": "apps",
				"namespace": "flux-system"}}),
			[]inventory.EntityID{inventory.NewEntityID(
				sources, "ocirepository", "flux-system", "apps")}},
		{"kustomization without a source kind", toolObject(
			"kustomize.toolkit.fluxcd.io/v1", "Kustomization",
			map[string]any{"sourceRef": map[string]any{"name": "apps"}}),
			nil},
		{"nodepool of karpenter on aws", clusterObject(
			"karpenter.sh/v1", "NodePool", map[string]any{
				"template": map[string]any{"spec": map[string]any{
					"nodeClassRef": map[string]any{
						"group": "karpenter.k8s.aws",
						"kind":  "EC2NodeClass", "name": "default"}}}}),
			[]inventory.EntityID{inventory.NewEntityID(
				"karpenter.k8s.aws", "ec2nodeclass", "", "default")}},
		{"nodeclaim of karpenter on azure", clusterObject(
			"karpenter.sh/v1", "NodeClaim", map[string]any{
				"nodeClassRef": map[string]any{
					"group": "karpenter.azure.com",
					"kind":  "AKSNodeClass", "name": "default"}}),
			[]inventory.EntityID{inventory.NewEntityID(
				"karpenter.azure.com", "aksnodeclass", "", "default")}},
		{"another kind of the tool's group", toolObject(
			"cert-manager.io/v1", "Issuer", map[string]any{}), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gvk := tt.obj.GroupVersionKind()
			id, ok := usedID(gvk.Group, KindFor(gvk.Kind), tt.obj)
			if tt.want == nil {
				assert.False(t, ok)
				return
			}
			require.True(t, ok)
			assert.Equal(t, tt.want[0], id)
			d, _ := NewUnstructuredSchema(
				gvk.Group, gvk.Kind).Describe(tt.obj)
			assert.Contains(t, d.Relations[inventory.References], id)
		})
	}
}

// clusterObject is toolObject for a kind without a namespace.
func clusterObject(
	apiVersion, kind string, spec map[string]any,
) *unstructured.Unstructured {
	obj := toolObject(apiVersion, kind, spec)
	obj.SetNamespace("")
	return obj
}

func TestToolResourcesIncludeWhatToolObjectsDependOn(t *testing.T) {
	have := map[Resource]bool{}
	for _, r := range ToolResources() {
		have[r] = true
	}
	for _, want := range []Resource{
		{Group: "cert-manager.io", Name: "issuers"},
		{Group: "cert-manager.io", Name: "clusterissuers"},
		{Group: "external-secrets.io", Name: "secretstores"},
		{Group: "external-secrets.io", Name: "clustersecretstores"},
		{Group: "source.toolkit.fluxcd.io", Name: "gitrepositories"},
		{Group: "source.toolkit.fluxcd.io", Name: "ocirepositories"},
		{Group: "source.toolkit.fluxcd.io", Name: "buckets"},
		{Group: "karpenter.sh", Name: "nodeclaims"},
		{Group: "karpenter.k8s.aws", Name: "ec2nodeclasses"},
		{Group: "keda.sh", Name: "scaledobjects"},
	} {
		assert.True(t, have[want], "%v is not read", want)
	}
}
