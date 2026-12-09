package dashboard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// An incident whose pods were deleted (a Job's pod, a replaced or
// evicted one) keeps the containers as they were at its last break,
// with the time they are from.
func TestDetailKeepsContainersOfDeletedPods(t *testing.T) {
	p := journaled()

	d := detailOf(t, contextServer(inventory.NewModel(
		inventory.Options{}), false, p), "j")

	require.Len(t, d.Containers, 1)
	assert.Equal(t, "api-1", d.Containers[0].Pod)
	assert.Equal(t, "OOMKilled", d.Containers[0].LastReason)
	assert.Equal(t, int64(1<<28), d.Containers[0].MemoryLimit)
	assert.Equal(t, d.Snapshot.At, d.ContainersAsOf)
}

// With no break to remember, the page lists no containers and sets no
// time.
func TestDetailWithoutBreaksHasNoGoneContainers(t *testing.T) {
	p := journaled()
	p.Journal.Breaks = nil

	d := detailOf(t, contextServer(inventory.NewModel(
		inventory.Options{}), false, p), "j")

	assert.Empty(t, d.Containers)
	assert.True(t, d.ContainersAsOf.IsZero())
}

// A pod deleted after its failure (replaced, evicted or a finished
// Job's) still shows the Warning events it raised.
func TestDetailKeepsWarningsOfDeletedPods(t *testing.T) {
	tm := newTestModel(t)
	root, pod := tm.deployment()
	tm.note(pod, "BackOff", "Back-off restarting failed container", 5,
		2*time.Minute)
	tm.apply(inventory.Observation{Kind: inventory.Gone, Entity: pod,
		At: testEpoch.Add(-time.Minute)})

	p := failingAt("w", root, testEpoch.Add(-time.Hour))
	p.Journal.Breaks = []incident.BreakSnapshot{{At: p.Opened,
		Reason: incident.BreakFirst, Containers: []incident.ContainerState{
			{Namespace: pod.Namespace, Pod: pod.Name, Container: "api"}}}}

	d := detailOf(t, contextServer(tm.m, false, p), "w")

	require.Len(t, d.Warnings, 1)
	assert.Equal(t, "BackOff", d.Warnings[0].Reason)
}
