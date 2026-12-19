package kube

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

func statusObject(
	apiVersion, kind string, status map[string]any,
) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": "x", "namespace": "chaos"},
		"status":   status,
	}}
}

func chaosStatus(records ...any) map[string]any {
	return map[string]any{"experiment": map[string]any{
		"desiredPhase": "Run", "containerRecords": records}}
}

func record(id, phase string) map[string]any {
	return map[string]any{"id": id, "phase": phase,
		"selectorKey": "."}
}

func pod(namespace, name string) inventory.EntityID {
	return inventory.CoreID(KindPod, namespace, name)
}

// The pods a chaos experiment has injected a fault into, and the nodes an
// upgrade plan is applying to, are linked from the tool's object.
func TestToolObjectsDisruptWhatTheirStatusNames(t *testing.T) {
	tests := []struct {
		name string
		obj  *unstructured.Unstructured
		want []inventory.EntityID
	}{
		{"pod chaos, pod record", statusObject("chaos-mesh.org/v1alpha1",
			"PodChaos", chaosStatus(record("shop/api-1", "Injected"))),
			[]inventory.EntityID{pod("shop", "api-1")}},
		{"network chaos, container record", statusObject(
			"chaos-mesh.org/v1alpha1", "NetworkChaos", chaosStatus(
				record("shop/api-1/app", "Injected"),
				record("shop/api-2", "Injected"))),
			[]inventory.EntityID{pod("shop", "api-1"), pod("shop", "api-2")}},
		{"only injected records", statusObject("chaos-mesh.org/v1alpha1",
			"StressChaos", chaosStatus(
				record("shop/api-1", "Not Injected"),
				record("shop/api-2", "Injected"))),
			[]inventory.EntityID{pod("shop", "api-2")}},
		{"upgrade plan", statusObject("upgrade.cattle.io/v1", "Plan",
			map[string]any{"applying": []any{"node-a", "node-b"}}),
			[]inventory.EntityID{inventory.CoreID(KindNode, "", "node-a"),
				inventory.CoreID(KindNode, "", "node-b")}},
		// Negative cases: nothing is linked.
		{"recovered experiment", statusObject("chaos-mesh.org/v1alpha1",
			"PodChaos", chaosStatus(record("shop/api-1", "Not Injected"))),
			nil},
		{"no records", statusObject("chaos-mesh.org/v1alpha1", "PodChaos",
			chaosStatus()), nil},
		{"record id of a machine, not a pod", statusObject(
			"chaos-mesh.org/v1alpha1", "PodChaos", chaosStatus(
				record("i-0abc", "Injected"),
				record("a/b/c/d", "Injected"),
				record("/api", "Injected"),
				record("shop/", "Injected"))), nil},
		{"a chaos kind that names no pod", statusObject(
			"chaos-mesh.org/v1alpha1", "AWSChaos", chaosStatus(
				record("shop/api-1", "Injected"))), nil},
		{"a kind of another group", statusObject("example.com/v1",
			"PodChaos", chaosStatus(record("shop/api-1", "Injected"))),
			nil},
		{"plan with nothing applying", statusObject("upgrade.cattle.io/v1",
			"Plan", map[string]any{"applying": []any{}}), nil},
		{"plan that lists an empty name", statusObject(
			"upgrade.cattle.io/v1", "Plan",
			map[string]any{"applying": []any{""}}), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gvk := tt.obj.GroupVersionKind()
			d, ok := NewUnstructuredSchema(
				gvk.Group, gvk.Kind).Describe(tt.obj)
			require.True(t, ok)
			assert.Equal(t, tt.want, d.Relations[inventory.Disrupts])
		})
	}
}

// One object never links more than maxTargets objects.
func TestToolTargetsAreBounded(t *testing.T) {
	var records []any
	for i := range maxTargets + 10 {
		records = append(records, record(
			fmt.Sprintf("shop/api-%d", i), "Injected"))
	}
	obj := statusObject("chaos-mesh.org/v1alpha1", "PodChaos",
		chaosStatus(records...))

	d, ok := NewUnstructuredSchema("chaos-mesh.org", "PodChaos").
		Describe(obj)

	require.True(t, ok)
	assert.Len(t, d.Relations[inventory.Disrupts], maxTargets)
}

func TestDisruptorWords(t *testing.T) {
	tests := []struct {
		name string
		id   inventory.EntityID
		want string
		ok   bool
	}{
		{"chaos experiment", inventory.NewEntityID("chaos-mesh.org",
			"podchaos", "chaos", "db-kill"),
			"chaos experiment db-kill", true},
		{"upgrade plan", inventory.NewEntityID("upgrade.cattle.io", "plan",
			"cattle-system", "server"), "upgrade plan server", true},
		{"a pod", pod("shop", "api"), "", false},
		{"a chaos kind that names no pod", inventory.NewEntityID(
			"chaos-mesh.org", "awschaos", "chaos", "x"), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DisruptorWords(tt.id)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// The watch keeps the whole status, so the records reach the schema.
func TestStatusTransformKeepsTheTargets(t *testing.T) {
	obj := statusObject("chaos-mesh.org/v1alpha1", "PodChaos",
		chaosStatus(record("shop/api-1", "Injected")))

	out, err := statusTransform(obj)
	require.NoError(t, err)
	d, ok := NewUnstructuredSchema("chaos-mesh.org", "PodChaos").Describe(out)

	require.True(t, ok)
	assert.Equal(t, []inventory.EntityID{pod("shop", "api-1")},
		d.Relations[inventory.Disrupts])
}

// Only a kind that lists targets declares the relation.
func TestDisruptsIsDeclaredByTargetKindsOnly(t *testing.T) {
	has := func(group, kind string) bool {
		return slices.Contains(NewUnstructuredSchema(group, kind).
			RelationTypes(), inventory.Disrupts)
	}
	assert.True(t, has("chaos-mesh.org", "PodChaos"))
	assert.True(t, has("upgrade.cattle.io", "Plan"))
	assert.False(t, has("chaos-mesh.org", "AWSChaos"))
	assert.False(t, has("example.com", "Plan"))
	assert.False(t, has("cert-manager.io", "Certificate"))
}
