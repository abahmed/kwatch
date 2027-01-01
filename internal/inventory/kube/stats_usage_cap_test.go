package kube

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A poll round stamps every reading with the round's start, so the
// containers share one seen time. On a cluster of thousands of
// containers, the one that was OOM-killed keeps its history across a
// restart, whatever its name.
func TestUsageCapKeepsARestartedContainer(t *testing.T) {
	l := newMemoryLog()
	round := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i := range 6000 {
		id := ContainerID(fmt.Sprintf("a-team-%d", i%40),
			fmt.Sprintf("web-%d", i), "app")
		for r := range 3 {
			at := round.Add(time.Duration(r-2) * time.Minute)
			l.note(id, "n1", round.Add(-time.Hour), at, 100<<20)
		}
	}
	oom := ContainerID("prod", "api-0", "api")
	l.note(oom, "n2", round.Add(-time.Hour), round.Add(-3*time.Minute),
		900<<20)
	for r := range 2 {
		at := round.Add(time.Duration(r-1) * time.Minute)
		l.note(oom, "n2", round.Add(-2*time.Minute), at, 100<<20)
	}
	saved := l.snapshot(round)
	_, kept := saved[oom]
	require.True(t, kept, "prod/api-0/api is saved")
	restored := newMemoryLog()
	restored.restore(saved, round.Add(time.Minute))
	require.NotNil(t, restored.containers[oom])
	assert.Equal(t, float64(900<<20), restored.containers[oom].prev.peak)
}

// Past the bound, the containers an open incident names come first,
// then those that restarted, then the most recently read; each tier in
// key order at the same reading time.
func TestWorthiestUsageOrder(t *testing.T) {
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ids := []inventory.EntityID{}
	worth := map[inventory.EntityID]int{}
	seen := map[inventory.EntityID]time.Time{}
	add := func(name string, w int, read time.Time) inventory.EntityID {
		id := ContainerID("ns", name, "app")
		ids, worth[id], seen[id] = append(ids, id), w, read
		return id
	}
	a := add("a", 0, at)
	add("b", 0, at.Add(-time.Minute))
	restarted := add("c", usageRestarted, at.Add(-time.Hour))
	open := add("d", usageOpen, at.Add(-2*time.Hour))
	got := worthiest(ids, 3,
		func(id inventory.EntityID) int { return worth[id] },
		func(id inventory.EntityID) time.Time { return seen[id] })
	assert.Equal(t, []inventory.EntityID{open, restarted, a}, got)
}

// The containers an open incident is about, through their pod or the
// workload that owns it, rank first.
func TestUsageOpenNamesContainerPodOrOwner(t *testing.T) {
	deploy := EntityFor("apps/v1", "Deployment", "ns", "api")
	p := &StatsPoller{cfg: StatsConfig{
		Open: func() []inventory.EntityID {
			return []inventory.EntityID{deploy,
				inventory.CoreID(KindPod, "ns", "web-0"),
				ContainerID("ns", "job-1", "main")}
		},
		Owner: func(pod inventory.EntityID) inventory.EntityID {
			if pod.Name == "api-1" {
				return deploy
			}
			return pod
		},
	}}
	open := p.openContainers()
	assert.True(t, open(ContainerID("ns", "api-1", "app")), "owner")
	assert.True(t, open(ContainerID("ns", "web-0", "app")), "pod")
	assert.True(t, open(ContainerID("ns", "job-1", "main")), "container")
	assert.False(t, open(ContainerID("ns", "other-0", "app")))
	assert.False(t, open(ContainerID("other", "web-0", "app")))
}

// A container's record of a full day, with every hour, three runs and
// the most ended runs kept, stays under 3 KiB: maxUsageRecords of them
// (about 105 MiB) fit the room the state file leaves for data it never
// evicts (storage.TestHistoryCapsLeaveRoomUnderTheSizeCap).
func TestUsageRecordSize(t *testing.T) {
	l := newMemoryLog()
	id := ContainerID("team-a", "service-a-5d8f7c9b4-x2k9p", "app")
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for m := 0; m < 24*60; m += 5 {
		at := start.Add(time.Duration(m) * time.Minute)
		run := start.Add(time.Duration(m/240*240) * time.Minute)
		l.note(id, "node-a", run, at, float64(123456789+m*4099))
		l.noteCPU(id, "node-a", at, 12.345+float64(m))
	}
	now := start.Add(24 * time.Hour)
	record := l.snapshot(now)[id]
	require.Len(t, record.Hours, 23)
	require.NotNil(t, record.Earlier)
	data, err := json.Marshal(record)
	require.NoError(t, err)
	size := len(data) + len(id.String())
	t.Logf("record %d bytes, %d records %.0f MiB", size, maxUsageRecords,
		float64(size*maxUsageRecords)/(1<<20))
	assert.Less(t, size, 3<<10)
}
