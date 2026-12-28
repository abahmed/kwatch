package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// liveFailures runs the detector over a container with a liveness probe
// (period 10s, timeout 15s, 8 failures allowed) whose event counts
// count failures over span, the last three minutes ago.
func liveFailures(
	ready bool, restarts float64, count int, span time.Duration,
) int {
	model := newTestModel()
	id := kube.ContainerID("kube-system", "apiserver", "main")
	observeEntity(model, id, podNodeNow.Add(-time.Hour),
		map[string]inventory.Value{
			kube.AttrRestarts:                      inventory.Number(restarts),
			kube.AttrState:                         inventory.Text("running"),
			kube.AttrReady:                         inventory.Bool(ready),
			kube.ProbeAttr("liveness", "period"):   inventory.Number(10),
			kube.ProbeAttr("liveness", "timeout"):  inventory.Number(15),
			kube.ProbeAttr("liveness", "failures"): inventory.Number(8),
		})
	last := podNodeNow.Add(-3 * time.Minute)
	model.Apply(inventory.Observation{
		Kind: inventory.Noted, Source: "test", At: last, Entity: id,
		Note: inventory.Note{
			At: last, FirstSeen: last.Add(-span), Source: "kubelet",
			Reason: unhealthyEvent, Count: count, Warning: true,
			Message: "Liveness probe failed: HTTP probe failed with " +
				"statuscode: 500",
		},
	})
	return len(Container{}.Detect(
		testDetectorContext(model, podNodeNow), entityOf(model, id)))
}

func TestScatteredLivenessFailuresOfAHealthyContainer(t *testing.T) {
	span := 18*time.Minute + 38*time.Second
	assert.Zero(t, liveFailures(true, 0, 3, span))
}

func TestLivenessFailuresStillReported(t *testing.T) {
	span := 18*time.Minute + 38*time.Second
	assert.Equal(t, 1, liveFailures(true, 0, 3, 20*time.Second),
		"failures in a row")
	assert.Equal(t, 1, liveFailures(false, 0, 3, span), "not ready")
	assert.Equal(t, 1, liveFailures(true, 2, 3, span), "restarted")
}

// An event that counts old scattered failures still reports the real
// kill that follows, at once and as a restart.
func TestLivenessKillAfterScatteredFailures(t *testing.T) {
	model := newTestModel()
	id := kube.ContainerID("kube-system", "apiserver", "main")
	observeEntity(model, id, podNodeNow.Add(-time.Hour),
		map[string]inventory.Value{
			kube.AttrRestarts:                      inventory.Number(1),
			kube.AttrState:                         inventory.Text("running"),
			kube.AttrReady:                         inventory.Bool(false),
			kube.AttrLastExitCode:                  inventory.Number(137),
			kube.AttrLastReason:                    inventory.Text("Error"),
			kube.AttrLastFinished:                  inventory.Time(podNodeNow),
			kube.ProbeAttr("liveness", "period"):   inventory.Number(10),
			kube.ProbeAttr("liveness", "failures"): inventory.Number(8),
		})
	model.Apply(inventory.Observation{
		Kind: inventory.Noted, Source: "test", At: podNodeNow, Entity: id,
		Note: inventory.Note{
			At: podNodeNow, FirstSeen: podNodeNow.Add(-time.Hour),
			Source: "kubelet", Reason: unhealthyEvent, Count: 11,
			Warning: true,
			Message: "Liveness probe failed: HTTP probe failed with " +
				"statuscode: 500",
		},
	})

	found := Container{}.Detect(
		testDetectorContext(model, podNodeNow), entityOf(model, id))

	var restarted string
	for _, f := range found {
		if f.Reason != reasons.LivenessProbeFailed {
			continue
		}
		for _, e := range f.Evidence {
			if e.Label == detection.EvidenceLivenessRestarted {
				restarted = e.Value
			}
		}
	}
	assert.Equal(t, "1", restarted)
}
