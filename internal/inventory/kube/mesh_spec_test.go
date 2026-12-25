package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestMeshTransformKeepsRulesAndCutsUnreadMatches(t *testing.T) {
	in := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "security.istio.io/v1", "kind": "AuthorizationPolicy",
		"metadata": map[string]any{"name": "p"},
		"status":   map[string]any{}, "data": "dropped",
		"spec": map[string]any{"rules": []any{map[string]any{
			"when": []any{"long"}, "from": []any{}}}}}}

	out, err := meshTransform(in)

	require.NoError(t, err)
	got := out.(*unstructured.Unstructured).Object
	assert.NotContains(t, got, "data")
	assert.Contains(t, got, "status")
	assert.Equal(t, map[string]any{"rules": []any{map[string]any{
		"when": true, "from": []any{}}}}, got["spec"])
}

func TestPolicySpecIsAbsentWhenTooLargeToKeep(t *testing.T) {
	big := make([]any, maxPolicySpecSize)
	u := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"rules": big}}}
	attrs := map[string]inventory.Value{}

	setPolicySpec(inventory.NewEntityID(istioGroup,
		kindAuthorizationPolicy, "a", "p"), u, attrs)

	assert.NotContains(t, attrs, AttrPolicySpec)
}
