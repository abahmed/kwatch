package inventory

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// savedMarks saves a workload with restarts at ten and forty minutes
// past t0 the way the state file does.
func savedMarks(t *testing.T, t0 time.Time) map[string]Baseline {
	t.Helper()
	b := NewBaselines()
	id := CoreID("deployment", "shop", "batch-worker")
	b.AddRestarts(id, 2, t0.Add(10*time.Minute))
	b.AddRestarts(id, 3, t0.Add(40*time.Minute))
	data, err := json.Marshal(b.TakeDirty())
	require.NoError(t, err)
	var out map[string]Baseline
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

// The restarts of the last hour survive a restart of kwatch; those
// older than the hour, and all of them after a long gap, do not.
func TestBaselineRestartMarksSurviveRestore(t *testing.T) {
	t0 := time.Date(2026, 10, 7, 10, 0, 0, 0, time.UTC)
	id := CoreID("deployment", "shop", "batch-worker")

	b := NewBaselines()
	b.Restore(savedMarks(t, t0), t0.Add(45*time.Minute))
	assert.Equal(t, 5.0, b.RestartsInLastHour(id, t0.Add(45*time.Minute)))

	later := NewBaselines()
	later.Restore(savedMarks(t, t0), t0.Add(75*time.Minute))
	assert.Equal(t, 3.0,
		later.RestartsInLastHour(id, t0.Add(75*time.Minute)),
		"the mark older than an hour is dropped")

	gap := NewBaselines()
	gap.Restore(savedMarks(t, t0), t0.Add(40*time.Minute+2*time.Hour))
	assert.Zero(t, gap.RestartsInLastHour(id,
		t0.Add(40*time.Minute+2*time.Hour)))
}

// An older file without marks restores none.
func TestBaselineWithoutMarksRestoresNone(t *testing.T) {
	var saved map[string]Baseline
	require.NoError(t, json.Unmarshal([]byte(
		`{"deployment/shop/batch-worker":{"Metrics":{},`+
			`"Updated":"2026-10-07T10:40:00Z"}}`), &saved))
	b := NewBaselines()
	b.Restore(saved, time.Date(2026, 10, 7, 10, 45, 0, 0, time.UTC))
	assert.Zero(t, b.RestartsInLastHour(
		CoreID("deployment", "shop", "batch-worker"),
		time.Date(2026, 10, 7, 10, 45, 0, 0, time.UTC)))
}

// A workload that restarts once every fifteen seconds has 200 restarts
// in fifty minutes. The hour counts every one of them, and the marks
// that hold them stay bounded: one per minute, which leaves the hour
// when its first restart is an hour old.
func TestBaselineRestartMarksCountEveryRestartOfTheHour(t *testing.T) {
	t0 := time.Date(2026, 10, 7, 10, 0, 0, 0, time.UTC)
	id := CoreID("deployment", "shop", "batch-worker")
	b := NewBaselines()
	for i := 0; i < 200; i++ {
		b.AddRestarts(id, 1, t0.Add(time.Duration(i)*15*time.Second))
	}
	now := t0.Add(50 * time.Minute)
	assert.Equal(t, 200.0, b.RestartsInLastHour(id, now))
	assert.LessOrEqual(t, len(b.TakeDirty()[id.String()].Marks),
		maxRestartMarks)
	b.AddRestarts(id, 1, t0.Add(80*time.Minute))
	assert.Equal(t, 117.0,
		b.RestartsInLastHour(id, t0.Add(80*time.Minute)),
		"minutes 0 to 20 have left the hour; 21 to 49 and the new one stay")
}
