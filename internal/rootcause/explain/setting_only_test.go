package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
)

// A wrong address in a setting is no failure of the pod by itself.
func TestASettingAloneIsNoFailure(t *testing.T) {
	setting := detection.Finding{Mode: detection.ModeServiceAddress,
		Health: detection.Degraded}
	crash := detection.Finding{Mode: detection.ModeCrashLoop,
		Health: detection.Failing}
	assert.False(t, unhealthy(setting))
	assert.True(t, unhealthy(crash))
	assert.Len(t, findingModes([]detection.Finding{setting, crash}), 1)
}
