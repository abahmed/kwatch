package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateDependencySlowLimit(t *testing.T) {
	cases := map[string]struct {
		slowMs  int
		timeout int
		wantErr string
	}{
		"default":        {1000, 5, ""},
		"off":            {0, 5, ""},
		"negative":       {-1, 5, "must be >= 0"},
		"at the timeout": {5000, 5, "below activeProbeMonitor.timeoutSeconds"},
		"beyond":         {9000, 5, "below activeProbeMonitor.timeoutSeconds"},
		"just under":     {4999, 5, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			errs := validateDependencySlow(ActiveProbeMonitor{
				DependencySlowMs: c.slowMs, TimeoutSeconds: c.timeout})

			if c.wantErr == "" {
				assert.Empty(t, errs)
				return
			}
			if assert.Len(t, errs, 1) {
				assert.Contains(t, errs[0].Error(), c.wantErr)
			}
		})
	}
}

func TestDefaultConfigSlowLimitIsOneSecond(t *testing.T) {
	assert.Equal(t, 1000, DefaultConfig().ActiveProbeMonitor.DependencySlowMs)
	assert.False(t, DefaultConfig().ActiveProbeMonitor.DependencyTLS,
		"a TLS handshake is opt-in")
}

func TestActiveProbeMonitorValidationRunsTheSlowLimitCheck(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ActiveProbeMonitor.Enabled = true
	cfg.ActiveProbeMonitor.DependencySlowMs = -5

	errs := validateActiveProbeMonitor(cfg)

	if assert.Len(t, errs, 1) {
		assert.Contains(t, errs[0].Error(), "dependencySlowMs")
	}
}
