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

func toolCondition(kind, status, reason string) map[string]any {
	return map[string]any{"type": kind, "status": status,
		"reason": reason, "message": reason,
		"lastTransitionTime": t0.Format(time.RFC3339)}
}

// Argo Rollouts keeps Healthy=False on a Rollout paused at a canary step.
func TestCustomIgnoresAPausedRollout(t *testing.T) {
	m, id := customFromObject(t, "argoproj.io/v1alpha1", "Rollout",
		map[string]any{"phase": "Paused", "conditions": []any{
			toolCondition("Available", "True", "AvailableReason"),
			toolCondition("Healthy", "False", "RolloutHealthy")}})

	got := evaluateAfterGrace(Custom{}, m, t0, time.Hour, id, nil)

	assert.Empty(t, got.Findings)
}

func TestCustomReportsToolConditionsOfTheirGroupOnly(t *testing.T) {
	const cnpg, argo = "postgresql.cnpg.io/v1", "argoproj.io/v1alpha1"
	for _, tc := range []struct {
		api, kind, condition, status string
		want                         int
	}{
		{cnpg, "Cluster", "ContinuousArchiving", "False", 1},
		{cnpg, "Cluster", "LastBackupSucceeded", "False", 1},
		{cnpg, "Cluster", "ContinuousArchiving", "True", 0},
		{argo, "ApplicationSet", "ErrorOccurred", "True", 1},
		{argo, "ApplicationSet", "ErrorOccurred", "False", 0},
		{"example.com/v1", "Thing", "ErrorOccurred", "True", 0},
	} {
		m, id := customFromObject(t, tc.api, tc.kind, map[string]any{
			"conditions": []any{toolCondition(tc.condition, tc.status,
				"Reason")}})

		got := evaluateAfterGrace(Custom{}, m, t0, time.Hour, id, nil)

		assert.Len(t, got.Findings, tc.want, tc.condition+tc.status)
	}
}

// A partly failed Velero backup is told, dated at the end of its run.
func TestGenericReportsAPartlyFailedBackup(t *testing.T) {
	id := inventory.CoreID("backup", "velero", "nightly")
	m := newTestModel()
	put(m, id, t0, map[string]inventory.Value{
		kube.AttrPhase:    inventory.Text("PartiallyFailed"),
		kube.AttrFinished: inventory.Time(t0),
	})

	got := evaluateAfterGrace(Generic{}, m, t0, time.Minute, id, nil)

	require.Len(t, got.Findings, 1)
	assert.Equal(t, reasons.PhaseFailed, got.Findings[0].Reason)
	assert.Equal(t, t0, got.Findings[0].Since.UTC())
}
