package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/abahmed/kwatch/internal/inventory"
)

// External Secrets serves a VaultDynamicSecret of its own. kwatch may not
// read it, and that says nothing about the Vault operator's kind.
func TestARefusedNamesakeLeavesTheToolsKindVerifiable(t *testing.T) {
	const kind inventory.Kind = "vaultdynamicsecret"
	generator := schema.GroupVersionResource{
		Group:   "generators.external-secrets.io",
		Version: "v1alpha1", Resource: "vaultdynamicsecrets"}
	operator := schema.GroupVersionResource{Group: "secrets.hashicorp.com",
		Version: "v1beta1", Resource: "vaultdynamicsecrets"}
	denied := &refusal{kindIssue: kindIssue{kind, ReasonPermissionDenied}}
	src := &DynamicSource{refused: map[schema.GroupVersionResource]*refusal{
		generator: denied}}

	_, known := src.KindState(kind)
	assert.False(t, known, "the generator is not the operator's kind")

	src.refused[operator] = denied
	state, known := src.KindState(kind)
	assert.True(t, known)
	assert.False(t, state.Synced, "the operator's own kind is refused")
}
