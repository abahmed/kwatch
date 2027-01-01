package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
)

// One restart in the last hour is a restart, not a rate.
func TestBaselineSaysOneRestartAsOne(t *testing.T) {
	got := restartingNote(t, detection.NormalUnjudged,
		"restarts 1×/h, usually none")
	assert.Contains(t, got, "Over the last week of this workload: "+
		"restarted once in the last hour, usually never.")
	assert.NotContains(t, got, "1×/h")

	got = restartingNote(t, detection.NormalUnjudged,
		"restarts 1×/h vs a usual 0.08×/h")
	assert.Contains(t, got, "restarted once in the last hour, against "+
		"a usual 0.08×/h.")
}

func TestBaselineKeepsTheRateOfMoreRestarts(t *testing.T) {
	for _, phrase := range []string{"restarts 12×/h, usually none",
		"restarts 1.5×/h vs a usual 0.2×/h"} {
		got := restartingNote(t, detection.NormalUnjudged, phrase)
		assert.Contains(t, got, phrase+".")
	}
}
