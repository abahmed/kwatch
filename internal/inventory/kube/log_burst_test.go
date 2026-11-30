package kube_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// observedBurst judges an observation the way the log-errors detector
// does.
func observedBurst(t *testing.T, o inventory.Observation) bool {
	t.Helper()
	num := func(key string) float64 {
		n, _ := o.Attributes[key].AsNumber()
		return n
	}
	return kube.IsErrorBurst(num(kube.AttrLogErrors),
		num(kube.AttrLogWindow), num(kube.AttrLogBaseline),
		num(kube.AttrLogBaselineSpan))
}

// stormWindows is quiet windows of one error line, then storm windows of
// 300 error lines.
func stormWindows(quiet, storm int) [][]string {
	var windows [][]string
	for range quiet {
		windows = append(windows, errorLines(1))
	}
	for range storm {
		windows = append(windows, errorLines(300))
	}
	return windows
}

// A storm that goes on stays a burst: its own windows are left out of the
// baseline, so it cannot raise its own bar.
func TestLogSampleStormDoesNotRaiseItsOwnBaseline(t *testing.T) {
	id := inventory.CoreID(kube.KindDeployment, "shop", "orders")
	at := time.Unix(1, 0)
	for storm := 1; storm <= 20; storm++ {
		o := kube.LogSampleObservation(id, at, stormWindows(10, storm))
		require.True(t, observedBurst(t, o),
			"storm window %d is still a burst", storm)
	}
	o := kube.LogSampleObservation(id, at, stormWindows(10, 20))
	base, _ := o.Attributes[kube.AttrLogBaseline].AsNumber()
	assert.EqualValues(t, 10, base, "only the quiet windows count")
}

// A permanently higher error rate is still learned: once the storm fills
// most of the hour of history, it is the workload's new normal.
func TestLogSampleLearnsANewNormal(t *testing.T) {
	id := inventory.CoreID(kube.KindDeployment, "shop", "orders")
	at := time.Unix(1, 0)
	learned := 0
	for storm := 1; storm <= 40; storm++ {
		o := kube.LogSampleObservation(id, at, stormWindows(30, storm))
		if !observedBurst(t, o) {
			learned = storm
			break
		}
	}
	require.NotZero(t, learned, "the storm becomes the new normal")
	assert.LessOrEqual(t, learned*2, 60, "within the hour of history")
	o := kube.LogSampleObservation(id, at, stormWindows(30, 40))
	assert.False(t, observedBurst(t, o), "and stays the normal")
}

// The live round keeps the same rule as the replayed observation.
func TestLogSampleRoundStormStaysABurst(t *testing.T) {
	h := newSampleHarness(t)
	h.workload("orders", true)
	ctx := context.Background()
	for i := range 20 {
		h.reader.lines = errorLines(1)
		if i >= 8 {
			h.reader.lines = errorLines(300)
		}
		h.round.Round(ctx)
		h.now = h.now.Add(2 * time.Minute)
	}
	require.Len(t, h.sent, 20)
	assert.True(t, observedBurst(t, h.sent[19]),
		"twelve windows into the storm it is still a burst")
}
