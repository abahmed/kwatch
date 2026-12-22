package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

func describeTool(
	t *testing.T, obj *unstructured.Unstructured,
) Description {
	t.Helper()
	gvk := obj.GroupVersionKind()
	d, ok := NewUnstructuredSchema(gvk.Group, gvk.Kind).Describe(obj)
	require.True(t, ok)
	return d
}

func argoApplication(status map[string]any) *unstructured.Unstructured {
	return healthObject("argoproj.io/v1alpha1", "Application", status)
}

func TestApplicationReadsOperationBeforeHealth(t *testing.T) {
	status, reason, message := readyOf(t, argoApplication(map[string]any{
		"health": map[string]any{"status": "Degraded"},
		"operationState": map[string]any{
			"phase": "Failed", "message": "apply failed"},
	}))
	assert.Equal(t, []string{"False", "Failed", "apply failed"},
		[]string{status, reason, message})

	_, reason, _ = readyOf(t, argoApplication(map[string]any{
		"health":         map[string]any{"status": "Degraded"},
		"operationState": map[string]any{"phase": "Running"},
	}))
	assert.Equal(t, "Degraded", reason)
}

func TestApplicationNormalStatesAreQuiet(t *testing.T) {
	for _, health := range []string{"Progressing", "Suspended", "Missing"} {
		status, _, _ := readyOf(t, argoApplication(map[string]any{
			"sync":           map[string]any{"status": "OutOfSync"},
			"health":         map[string]any{"status": health},
			"operationState": map[string]any{"phase": "Running"},
		}))
		assert.Empty(t, status, health)
	}
}

func TestApplicationErrorConditionsHoldByPresence(t *testing.T) {
	d := describeTool(t, argoApplication(map[string]any{
		"conditions": []any{
			map[string]any{"type": "ComparisonError", "message": "no repo"},
			map[string]any{"type": "OrphanedResourceWarning"},
		}}))

	assert.Equal(t, "True",
		d.Attributes[ConditionKey("ComparisonError")].AsText())
	assert.Empty(t,
		d.Attributes[ConditionKey("OrphanedResourceWarning")].AsText())
}

func TestApplicationAppliesItsWorkloads(t *testing.T) {
	d := describeTool(t, argoApplication(map[string]any{
		"resources": []any{
			map[string]any{"group": "apps", "kind": "Deployment",
				"namespace": "shop", "name": "api"},
			map[string]any{"kind": "ConfigMap", "namespace": "shop",
				"name": "cfg"},
		}}))

	assert.Equal(t, []inventory.EntityID{
		inventory.CoreID(KindDeployment, "shop", "api"),
	}, d.Relations[inventory.Applies])
}

func helmReleaseObject(
	spec map[string]any,
) *unstructured.Unstructured {
	u := healthObject("helm.toolkit.fluxcd.io/v2", "HelmRelease",
		map[string]any{})
	u.Object["spec"] = spec
	return u
}

func TestHelmReleaseLinksItsReleaseAndSource(t *testing.T) {
	obj := helmReleaseObject(map[string]any{
		"targetNamespace": "prod",
		"chart": map[string]any{"spec": map[string]any{
			"chart": "api",
			"sourceRef": map[string]any{
				"kind": "HelmRepository", "name": "charts"},
		}},
	})
	cached, err := statusTransform(obj)
	require.NoError(t, err)

	d := describeTool(t, cached.(*unstructured.Unstructured))

	assert.Equal(t, []inventory.EntityID{HelmReleaseID("prod", "prod-db")},
		d.Relations[inventory.Applies])
	assert.Contains(t, d.Relations[inventory.References],
		inventory.NewEntityID("source.toolkit.fluxcd.io",
			"helmrepository", "shop", "charts"))
}

func TestHelmReleaseChartRefSource(t *testing.T) {
	d := describeTool(t, helmReleaseObject(map[string]any{
		"releaseName": "api",
		"chartRef": map[string]any{
			"kind": "OCIRepository", "name": "oci"},
	}))

	assert.Equal(t, []inventory.EntityID{HelmReleaseID("shop", "api")},
		d.Relations[inventory.Applies])
	assert.Contains(t, d.Relations[inventory.References],
		inventory.NewEntityID("source.toolkit.fluxcd.io",
			"ocirepository", "shop", "oci"))
}

func TestMultiSourceDeploysNameOnlyTheChangedSource(t *testing.T) {
	entry := func(at string, revisions ...any) any {
		return map[string]any{"deployedAt": at, "revisions": revisions,
			"sources": []any{
				map[string]any{"repoURL": "https://git.example.com/a"},
				map[string]any{"repoURL": "https://git.example.com/b"},
			}}
	}
	d := describeTool(t, argoApplication(map[string]any{
		"history": []any{
			entry("2026-01-01T00:00:00Z", "1111111", "2222222"),
			entry("2026-01-02T00:00:00Z", "1111111", "3333333"),
			entry("2026-01-03T00:00:00Z", "4444444", "5555555"),
		}}))

	assert.Equal(t, "|2026-01-02T00:00:00Z|3333333|"+
		"https://git.example.com/b",
		d.Attributes[AttrDeploys].AsText())
}
