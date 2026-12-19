package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

const refreshMessage = "MountVolume.SetUp failed for volume \"cfg\" : " +
	"references non-existent config key: app.yaml"

// repeating puts a repeating event on a ready pod: first seen at t0, last
// seen span later.
func repeating(
	reason string, span time.Duration, ready bool,
) (*inventory.Model, inventory.EntityID) {
	m, id := steadyPod(ready, reason)
	m.Apply(inventory.Observation{
		Kind: inventory.Noted, Source: "test", At: t0.Add(span),
		Entity: id, Note: inventory.Note{
			At: t0.Add(span), FirstSeen: t0, Source: "kubelet",
			Reason: reason, Message: refreshMessage, Count: 9,
			Warning: true,
		},
	})
	return m, id
}

func refreshFindings(
	m *inventory.Model, id inventory.EntityID, span time.Duration,
) []detection.Finding {
	ctx := testDetectorContext(m, t0.Add(span+time.Minute))
	return Event{}.Detect(ctx, entityOf(m, id))
}

// A volume that keeps failing on a ready pod is reported, low priority,
// once it has lasted StaleVolumeHold; a shorter burst is evidence only.
func TestEventVolumeRefreshFailingOnAReadyPodWaitsForTheHold(t *testing.T) {
	for _, reason := range []string{"FailedMount", "FailedAttachVolume"} {
		t.Run(reason, func(t *testing.T) {
			m, id := repeating(reason, StaleVolumeHold-time.Minute, true)
			assert.Empty(t, refreshFindings(m, id, StaleVolumeHold-time.Minute))

			m, id = repeating(reason, StaleVolumeHold, true)
			got := refreshFindings(m, id, StaleVolumeHold)
			require.Len(t, got, 1)
			assert.Equal(t, detection.Info, got[0].Severity)
			assert.Equal(t, "Cannot refresh volume cfg: "+refreshMessage+
				"; the pod is still serving", got[0].Summary)
		})
	}
}

// The hold applies to a ready pod only: a pod that is not ready keeps
// the finding at its own severity, and no other reason is held.
func TestEventVolumeRefreshHoldKeepsOtherCasesAsTheyWere(t *testing.T) {
	m, id := repeating("FailedMount", StaleVolumeHold, false)
	got := refreshFindings(m, id, StaleVolumeHold)
	require.Len(t, got, 1)
	assert.Equal(t, detection.Critical, got[0].Severity)

	m, id = repeating("ProbeWarning", StaleVolumeHold, true)
	assert.Empty(t, refreshFindings(m, id, StaleVolumeHold))
}
