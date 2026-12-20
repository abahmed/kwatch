package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestValidateDependencySlowLimit(t *testing.T) {
	cases := map[string]struct {
		slowMs  int
		timeout int
		wantErr string
	}{
		"default":             {1000, 5, ""},
		"off":                 {0, 5, ""},
		"negative":            {-1, 5, "must be >= 0"},
		"at the timeout":      {5000, 5, ""},
		"beyond":              {9000, 5, ""},
		"default, 1s timeout": {1000, 1, ""},
		"just under":          {4999, 5, ""},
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

func TestAuthSessionLifetimeCannotExceedTheDashboardSession(t *testing.T) {
	cases := map[string]struct {
		auth, dashboard time.Duration
		bad             bool
	}{
		"shorter":          {time.Hour, 12 * time.Hour, false},
		"equal":            {12 * time.Hour, 12 * time.Hour, false},
		"longer":           {24 * time.Hour, 12 * time.Hour, true},
		"longer than dflt": {24 * time.Hour, 0, true},
		"within default":   {6 * time.Hour, 0, false},
	}
	for name, c := range cases {
		errs := validateSSOLifetime(c.auth.String(), c.dashboard)
		assert.Equal(t, c.bad, len(errs) > 0, name)
	}
}

func TestAllowEmailsNeedLocalPartAndDomain(t *testing.T) {
	for _, e := range []string{"@corp.example", "ada@", "ada"} {
		errs := validateAllowEntries(DashboardAllow{Emails: []string{e}})
		if assert.Len(t, errs, 1, e) {
			assert.Contains(t, errs[0].Error(), "allow.domains")
		}
	}
	assert.Empty(t, validateAllowEntries(
		DashboardAllow{Emails: []string{"ada@corp.example"}}))
}
