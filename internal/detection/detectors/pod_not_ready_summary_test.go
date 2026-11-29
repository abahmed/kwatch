package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// A pod whose not-ready start is unknown is never said to have been
// unready since the zero time, which reads as centuries.
func TestNotReadySummaryWithoutAStart(t *testing.T) {
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	assert.Equal(t, "Pod is not ready", notReadySummary(now, time.Time{}))
	assert.Equal(t, "Pod has not been ready for 5m",
		notReadySummary(now, now.Add(-5*time.Minute)))
}
