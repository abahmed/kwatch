package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// steadyPod puts a pod that has been ready since long before t0 (or is not
// ready at all) and a Warning of reason on it at t0.
func steadyPod(
	ready bool, reason string,
) (*inventory.Model, inventory.EntityID) {
	m := newTestModel()
	id := inventory.CoreID(kube.KindPod, "shop", "api-0")
	put(m, id, t0.Add(-time.Hour), map[string]inventory.Value{
		kube.AttrReady:      inventory.Bool(ready),
		kube.AttrReadySince: inventory.Time(t0.Add(-time.Hour)),
	})
	warn(m, id, t0, reason, "a warning")
	return m, id
}

func steadyFindings(m *inventory.Model, id inventory.EntityID) []string {
	ctx := testDetectorContext(m, t0.Add(time.Minute))
	return findingReasons(Event{}.Detect(ctx, entityOf(m, id)))
}

// A pod that was ready before the event and still is gets no finding for
// a volume or probe warning: nothing it did changed. The same event on a
// pod that is not ready (stuck in ContainerCreating) still counts.
func TestEventWarningOnAReadyPodIsEvidenceOnly(t *testing.T) {
	for _, reason := range []string{
		"FailedMount", "FailedAttachVolume", "ProbeWarning",
	} {
		t.Run(reason, func(t *testing.T) {
			m, id := steadyPod(true, reason)
			assert.Empty(t, steadyFindings(m, id), "ready pod")

			m, id = steadyPod(false, reason)
			assert.Equal(t, []string{reason}, steadyFindings(m, id),
				"pod not ready")
		})
	}
}

// A controller that met a refusal but has every pod ready has nothing to
// report; one still short of pods keeps its finding.
func TestEventFailedCreateOnAFullyReadyWorkloadIsEvidenceOnly(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ready float64
		want  []string
	}{
		{"all ready", 2, []string{}},
		{"short of pods", 1, []string{"FailedCreate"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestModel()
			id := inventory.CoreID(kube.KindReplicaSet, "shop", "api-x")
			put(m, id, t0.Add(-time.Hour), map[string]inventory.Value{
				kube.AttrReplicas:      inventory.Number(2),
				kube.AttrReadyReplicas: inventory.Number(tc.ready),
			})
			warn(m, id, t0, "FailedCreate", quotaFailedCreate)
			assert.Equal(t, tc.want, steadyFindings(m, id))
		})
	}
}
