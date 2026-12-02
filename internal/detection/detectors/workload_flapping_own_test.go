package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A StatefulSet's pod deleted and created again under its name keeps
// the record of the earlier pod: its Ready changes from before the new
// pod was created are not the new pod's, and its first Ready is part of
// starting.
func TestRecentFlipsLeaveOutAnEarlierPodOfTheName(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 12, 0, 0, time.UTC)
	created := now.Add(-100 * time.Second)
	pod := inventory.Entity{Attributes: map[string]inventory.Attribute{
		kube.AttrReady: {Value: inventory.Bool(true),
			Flips: []time.Time{now.Add(-2 * time.Minute), created}},
		kube.AttrCreated: {Value: inventory.Time(created)},
	}}
	times, downs := recentFlips(now, pod, flapWindow)
	assert.Empty(t, times)
	assert.Zero(t, downs)

	delete(pod.Attributes, kube.AttrCreated)
	times, downs = recentFlips(now, pod, flapWindow)
	assert.Len(t, times, 2, "without a creation time every flip counts")
	assert.Equal(t, 1, downs)
}
