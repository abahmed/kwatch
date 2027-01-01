package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// readinessFailures is the workload metric the readiness probe failures
// of its pods are learned under.
var readinessFailures = inventory.WarningMetric(
	inventory.WarningTopic(unhealthyEvent, kube.ReadinessTopic))

// A workload that usually fails its readiness probe a few times an
// hour flaps now. Its probe Event has counted up for hours: only the
// failures of the last hour are set against the usual, not its whole
// count, so the flapping is not called unusual for it.
func TestFlapJudgementCountsOnlyTheFailuresOfTheHour(t *testing.T) {
	model, deploy, pods := flapRig()
	for hour := range 12 {
		model.Baselines().Add(deploy,
			readinessFailures, 8,
			t0.Add(time.Duration(hour-12)*time.Hour))
	}
	probe := func(count int, at time.Time) {
		model.Apply(inventory.Observation{Kind: inventory.Noted,
			Source: "test", At: at, Entity: pods[0],
			Note: inventory.Note{At: at, Reason: "Unhealthy",
				Message: flapProbeMessage, Count: count, Warning: true,
				Origin: "event-a"}})
	}
	probe(400, t0.Add(-2*time.Hour))
	for i := 1; i <= 6; i++ {
		probe(400+i, t0.Add(time.Duration(i)*40*time.Second))
	}
	toggle(model, pods[0], t0.Add(time.Minute), 30*time.Second, 8)

	f, ok := flappingOf(detectFlap(model, deploy, t0.Add(5*time.Minute)))

	require.True(t, ok)
	assert.NotEqual(t, detection.NormalUnusual, f.Normal)
	assert.Contains(t, evidenceOf(f, detection.EvidenceBaseline),
		"readiness probe failures 6×/h")
}
