package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// customFromObject describes an unstructured object as the watch does
// and records it in a model.
func customFromObject(
	t *testing.T, apiVersion, kind string, status map[string]any,
) (*inventory.Model, inventory.EntityID) {
	t.Helper()
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": "web", "namespace": "shop"},
		"status":   status,
	}}
	gvk := obj.GroupVersionKind()
	d, ok := kube.NewUnstructuredSchema(gvk.Group, gvk.Kind).Describe(obj)
	require.True(t, ok)
	m := newTestModel()
	put(m, d.ID, t0, d.Attributes)
	return m, d.ID
}

// A status string that says the object fails is reported by the
// custom-resource detector like a failing Ready condition: a Warning
// after the same grace, with the operator's message as evidence.
func TestCustomReportsAFailingHealthField(t *testing.T) {
	m, id := customFromObject(t, "argoproj.io/v1alpha1", "Rollout",
		map[string]any{"phase": "Degraded", "message": "pods unavailable"})

	// The status says nothing of when it began: the grace counts from
	// the first sighting, as for a condition without a transition time.
	early := evaluateAfterGrace(Custom{}, m, t0, time.Minute, id, nil)
	assert.Empty(t, early.Findings)

	got := evaluateAfterGrace(Custom{}, m, t0, DefaultCustomFailing,
		id, nil)
	require.Len(t, got.Findings, 1)
	assert.Equal(t, reasons.CustomResourceFailure, got.Findings[0].Reason)
	assert.Equal(t, "Reports Ready=False (Degraded)",
		got.Findings[0].Summary)
	assert.Equal(t, "pods unavailable",
		got.Findings[0].Evidence[0].Value)
}

func TestCustomIgnoresAHealthyHealthField(t *testing.T) {
	for _, status := range []map[string]any{
		{"phase": "Healthy"}, {"phase": "Progressing"},
	} {
		m, id := customFromObject(t, "argoproj.io/v1alpha1", "Rollout",
			status)

		got := evaluateAfterGrace(Custom{}, m, t0, time.Hour, id, nil)

		assert.Empty(t, got.Findings, status["phase"])
	}
}
