package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/config"
)

// oldProblemDays reaches the incident lifecycle.
func TestOldProblemDaysReachesTheLifecycle(t *testing.T) {
	cfg := &config.Config{OldProblemDays: 45}
	assert.Equal(t, 45*24*time.Hour,
		testBuild(t, cfg).incidentConfig().OldProblem)
	assert.Zero(t, testBuild(t, &config.Config{}).incidentConfig().OldProblem)
}
