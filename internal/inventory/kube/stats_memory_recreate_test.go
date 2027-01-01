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

// podSummary is a kubelet summary of the pod db/web-0 with one
// container, app, started at started and using bytes.
func podSummary(
	t *testing.T, uid string, started time.Time, bytes float64,
) statsSummary {
	t.Helper()
	raw := fmt.Sprintf(`{"pods":[{"podRef":{"name":"web-0",`+
		`"namespace":"db","uid":%q},"containers":[{"name":"app",`+
		`"startTime":%q,"memory":{"workingSetBytes":%d}}]}]}`,
		uid, started.Format(time.RFC3339), uint64(bytes))
	var s statsSummary
	require.NoError(t, json.Unmarshal([]byte(raw), &s))
	return s
}

// A StatefulSet pod web-0 is replaced by a rollout: the old pod ran 3h
// climbing to 1.4Gi on node a; the new pod (another UID, same name)
// starts 20s later on node b and uses 200Mi. The new pod never
// restarted, so it has no previous run, and its peak is its own.
func TestMemoryHistoryStartsOverForARecreatedPod(t *testing.T) {
	p := &StatsPoller{memory: newMemoryLog()}
	oldStart := memoryT0
	for i := 0; i <= 180; i += 5 {
		p.podUsageObservations("a", podSummary(t, "uid-old", oldStart,
			float64(500+i*5)*mib), oldStart.Add(time.Duration(i)*time.Minute))
	}
	newStart := oldStart.Add(3*time.Hour + 20*time.Second)
	p.podUsageObservations("b", podSummary(t, "uid-new", newStart,
		200*mib), newStart.Add(30*time.Second))

	attrs := p.memory.observations("b", newStart.Add(time.Minute))[0].
		Attributes
	assert.NotContains(t, attrs, AttrMemoryPrevPeak,
		"the old pod's run is not the new pod's previous run")
	assert.Equal(t, float64(200*mib), attrNumber(attrs, AttrMemoryPeak24h))
}

// The same pod restarting keeps its history: the run before is its
// previous run.
func TestMemoryHistoryKeepsTheSamePodsRuns(t *testing.T) {
	p := &StatsPoller{memory: newMemoryLog()}
	first := memoryT0
	p.podUsageObservations("a", podSummary(t, "uid-1", first, 900*mib),
		first.Add(time.Minute))
	again := first.Add(time.Hour)
	p.podUsageObservations("a", podSummary(t, "uid-1", again, 100*mib),
		again.Add(time.Minute))

	attrs := p.memory.observations("a", again.Add(2*time.Minute))[0].
		Attributes
	assert.Equal(t, float64(900*mib), attrNumber(attrs, AttrMemoryPrevPeak))
}

// A stored record keeps the pod's UID. One saved before the UID was
// stored loads and takes the UID of the next reading; one of another
// pod under the same name starts over.
func TestUsageRecordPodUID(t *testing.T) {
	id := ContainerID("db", "web-0", "app")
	p := &StatsPoller{memory: newMemoryLog()}
	p.podUsageObservations("a", podSummary(t, "uid-1", memoryT0, 900*mib),
		memoryT0.Add(time.Minute))
	now := memoryT0.Add(2 * time.Minute)
	record := p.memory.snapshot(now)[id]
	assert.Equal(t, "uid-1", record.UID)

	// A record as an older version stored it, without "uid".
	stripped := record
	stripped.UID = ""
	data, err := json.Marshal(stripped)
	require.NoError(t, err)
	require.NotContains(t, string(data), `"uid"`)
	var older UsageRecord
	require.NoError(t, json.Unmarshal(data, &older))
	for _, tc := range []struct {
		name   string
		stored UsageRecord
		peak   float64
	}{
		{"older record", older, 900 * mib},
		{"another pod", record, 100 * mib},
	} {
		q := &StatsPoller{memory: newMemoryLog()}
		require.Equal(t, 1, q.memory.restore(
			map[inventory.EntityID]UsageRecord{id: tc.stored}, now))
		q.podUsageObservations("a", podSummary(t, "uid-2", memoryT0,
			100*mib), now.Add(time.Minute))
		attrs := q.memory.observations("a", now.Add(2*time.Minute))[0].
			Attributes
		assert.Equal(t, tc.peak, attrNumber(attrs, AttrMemoryPeak24h),
			tc.name)
	}
}
