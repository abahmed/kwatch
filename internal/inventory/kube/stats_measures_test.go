package kube

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

var measuredAt = time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)

// measuring is a poller whose pods all belong to StatefulSet shop/db.
func measuring(history MeasureHistory) *StatsPoller {
	db := inventory.CoreID(KindStatefulSet, "shop", "db")
	return NewStatsPoller(StatsConfig{Measures: history,
		Owner: func(inventory.EntityID) inventory.EntityID { return db }})
}

// lastNotes feeds one value of signal per minute from start and returns
// the notes of the last one.
func lastNotes(
	p *StatsPoller, start time.Time, signal string, values []float64,
) []inventory.Observation {
	var out []inventory.Observation
	for i, v := range values {
		out = p.measureNotes([]measure{{signal: signal, value: v,
			pod: inventory.CoreID(KindPod, "shop", "db-0"), part: "db"}},
			start.Add(time.Duration(i)*time.Minute))
	}
	return out
}

func repeated(n int, value float64, then ...float64) []float64 {
	out := make([]float64, 0, n+len(then))
	for range n {
		out = append(out, value)
	}
	return append(out, then...)
}

func TestMeasureHighNowAndNotBeforeIsEvidence(t *testing.T) {
	notes := lastNotes(measuring(nil), measuredAt, SignalDiskWait,
		repeated(20, 0.05, 0.9))
	require.Len(t, notes, 1)
	assert.Equal(t, "db", notes[0].Entity.Name)
	ev := MetricEvidenceOf([]inventory.Note{notes[0].Note})
	require.Len(t, ev, 1)
	assert.Equal(t, MetricSaturated, ev[0].State)
	assert.InDelta(t, 0.9, ev[0].Peak, 0.001)
	assert.InDelta(t, 0.05, ev[0].Base, 0.001)

	for name, values := range map[string][]float64{
		"no past to compare with": repeated(4, 0.05, 0.9),
		"not high":                repeated(20, 0.05, 0.3),
		"always high":             repeated(20, 0.6, 0.9),
		"high for long":           repeated(20, 0.05, repeated(12, 0.9)...),
	} {
		assert.Empty(t, lastNotes(measuring(nil), measuredAt,
			SignalDiskWait, values), name)
	}
}

func TestMeasureHighEveryNightIsUsual(t *testing.T) {
	history := inventory.NewBaselines()
	for night := range 4 {
		p := measuring(history)
		notes := lastNotes(p, measuredAt.AddDate(0, 0, night),
			SignalCPUWait, repeated(20, 0.02, 0.8))
		if night < usualHours {
			assert.NotEmpty(t, notes, "night %d", night)
		} else {
			assert.Empty(t, notes, "night %d", night)
		}
	}
}

func TestMeasuresOfGonePodsAreForgotten(t *testing.T) {
	p := measuring(nil)
	lastNotes(p, measuredAt, SignalLatency, []float64{0.1})
	p.measures.forgetBefore(measuredAt.Add(time.Second))
	assert.Empty(t, p.measures.past)
}

func TestPodMeasuresReadPressureAndNetworkErrors(t *testing.T) {
	const body = `{"pods":[{"podRef":{"name":"db-0","namespace":"shop"},
"network":{"interfaces":[{"rxErrors":%s,"txErrors":0}]},
"containers":[{"name":"db","cpu":{"usageNanoCores":5,
"psi":{"some":{"avg60":50}}},"memory":{"workingSetBytes":7,
"psi":{"some":{"avg60":25}}},"io":{"psi":{"some":{"avg60":75}}}}]}]}`
	read := func(errors string) statsSummary {
		var s statsSummary
		require.NoError(t, json.Unmarshal(
			[]byte(strings.Replace(body, "%s", errors, 1)), &s))
		return s
	}
	p := measuring(nil)
	p.podMeasures(read("0"), measuredAt)
	got := map[string]float64{}
	for _, m := range p.podMeasures(read("120"),
		measuredAt.Add(time.Minute)) {
		got[m.signal] = m.value
	}
	assert.Equal(t, map[string]float64{SignalCPUWait: 0.5,
		SignalMemoryWait: 0.25, SignalDiskWait: 0.75,
		SignalNetworkErrors: 2}, got)
}
