package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A node a tool marked by annotation says who; other annotations, and the
// annotation's value, change nothing.
func TestNodeSchemaReadsToolMarks(t *testing.T) {
	tests := []struct {
		name        string
		annotations map[string]string
		want        string
	}{
		{"kured is rebooting the node", map[string]string{
			"weave.works/kured-reboot-in-progress": "2026-12-01T10:00:00Z"},
			"kured, rebooting the node for pending updates"},
		{"kured with an empty value", map[string]string{
			"weave.works/kured-reboot-in-progress": ""},
			"kured, rebooting the node for pending updates"},
		// Negative cases.
		{"no annotations", nil, ""},
		{"kured's other annotation is no mark", map[string]string{
			"weave.works/kured-most-recent-reboot-needed": "x"}, ""},
		{"an unrelated annotation", map[string]string{"team": "a"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := node("node1")
			n.Annotations = tt.annotations

			desc, ok := kube.NodeSchema{}.Describe(n)

			assert.True(t, ok)
			got, found := desc.Attributes[kube.AttrDisruptedBy]
			assert.Equal(t, tt.want != "", found)
			if found {
				assert.Equal(t, tt.want, got.AsText())
			}
		})
	}
}
