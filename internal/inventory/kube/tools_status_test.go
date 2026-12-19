package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// A tool is listed only when the cluster serves its API group: read
// when any of its types is watched, not readable when none is.
func TestToolStatesListInstalledTools(t *testing.T) {
	watched := []schema.GroupVersionResource{
		{Group: "cert-manager.io", Resource: "certificates"},
		{Group: "apps", Resource: "deployments"},
	}
	other := []schema.GroupVersionResource{
		{Group: "cert-manager.io", Resource: "issuers"},
		{Group: "external-secrets.io", Resource: "externalsecrets"},
	}

	assert.Equal(t, []ToolState{
		{Name: "External Secrets Operator", State: ToolNotReadable},
		{Name: "cert-manager", State: ToolRead},
	}, toolStates(watched, other))
	assert.Empty(t, toolStates(nil, nil))
}
