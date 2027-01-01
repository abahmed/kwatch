package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
)

// A large workload that usually restarts 70 times an hour now restarts
// 200 times in fifty minutes, each restart seen on its own. The spike is
// counted in full and is not excused as usual.
func TestARestartSpikeOverABusyUsualIsNotUsual(t *testing.T) {
	r := newBaselineRig(nil)
	b := r.m.Baselines()
	hours := 14
	start := t0.Truncate(time.Hour).Add(-time.Duration(hours+1) * time.Hour)
	b.Touch(r.dep, start)
	for h := 1; h <= hours; h++ {
		b.AddRestarts(r.dep, 70, start.Add(time.Duration(h)*time.Hour))
	}
	for i := 0; i < 200; i++ {
		at := t0.Add(-50*time.Minute + time.Duration(i)*15*time.Second)
		b.AddRestarts(r.dep, 1, at)
	}
	assert.Equal(t, 200.0, b.RestartsInLastHour(r.dep, t0))
	got := r.findings()
	require.Len(t, got, 1)
	assert.Equal(t, reasons.HighRestartCount, got[0].Reason)
	assert.NotEqual(t, detection.NormalUsual, got[0].Normal,
		"a 200 an hour spike over a usual 70 is not usual")
}
