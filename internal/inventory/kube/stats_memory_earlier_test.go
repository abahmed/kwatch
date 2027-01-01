package kube

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// longThenShort records a run of eleven hours from 250Mi to 380Mi, a
// run of two minutes up to 400Mi, and the first reading of a third run,
// and returns the time of that reading.
func longThenShort(log *memoryLog, id inventory.EntityID) time.Time {
	for i, size := range []float64{250, 300, 380} {
		at := memoryT0.Add(time.Duration(i) * 330 * time.Minute)
		log.note(id, "a", memoryT0, at, size*mib)
	}
	short := memoryT0.Add(11*time.Hour + time.Minute)
	log.note(id, "a", short, short, 300*mib)
	log.note(id, "a", short, short.Add(time.Minute), 400*mib)
	third := short.Add(3 * time.Minute)
	log.note(id, "a", third, third, 200*mib)
	return third
}

// Once a container runs again after a short run, the previous run is
// that short run; the long run before it is still told.
func TestMemoryLogTellsTheRunBeforeThePreviousOne(t *testing.T) {
	log := newMemoryLog()
	id := ContainerID("shop", "service-a-1", "app")
	third := longThenShort(log, id)

	attrs := log.observations("a", third)[0].Attributes

	assert.Equal(t, 60.0, attrNumber(attrs, AttrMemoryPrevSeconds))
	assert.Equal(t, 250.0*mib, attrNumber(attrs, AttrMemoryEarlierStart))
	assert.Equal(t, 380.0*mib, attrNumber(attrs, AttrMemoryEarlierPeak))
	assert.Equal(t, 11*time.Hour.Seconds(),
		attrNumber(attrs, AttrMemoryEarlierSeconds))
	assert.True(t, memoryT0.Add(11*time.Hour).Equal(
		attrs[AttrMemoryEarlierEnded].AsTime()))
}

func TestMemoryLogTellsNoEarlierRunBeforeTwoEnded(t *testing.T) {
	log := newMemoryLog()
	id := ContainerID("shop", "service-a-1", "app")
	log.note(id, "a", memoryT0, memoryT0, 300*mib)
	restarted := memoryT0.Add(time.Hour)

	attrs := noted(log, id, restarted, restarted, 100*mib)

	assert.Contains(t, attrs, AttrMemoryPrevStart)
	assert.NotContains(t, attrs, AttrMemoryEarlierStart)
}

func TestUsageHistoryRestoresTheEarlierRun(t *testing.T) {
	log := newMemoryLog()
	id := ContainerID("shop", "service-a-1", "app")
	now := longThenShort(log, id)
	want := log.observations("a", now)[0].Attributes

	data, err := json.Marshal(log.snapshot(now)[id])
	require.NoError(t, err)
	var record UsageRecord
	require.NoError(t, json.Unmarshal(data, &record))
	restored := newMemoryLog()
	restored.restore(map[inventory.EntityID]UsageRecord{id: record}, now)

	got := restored.observations("a", now)
	require.Len(t, got, 1)
	assert.Equal(t, want[AttrMemoryEarlierStart],
		got[0].Attributes[AttrMemoryEarlierStart])
	assert.Equal(t, want[AttrMemoryEarlierSeconds],
		got[0].Attributes[AttrMemoryEarlierSeconds])
}
