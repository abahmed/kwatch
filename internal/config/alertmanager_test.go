package config

import (
	"errors"
	"strings"
	"testing"
)

const goodToken = "0123456789abcdef0123456789abcdef"

func amConfig(a Alertmanager) *Config {
	cfg := DefaultConfig()
	a.RateLimit.PerMinute = cmpOr(a.RateLimit.PerMinute, 60)
	cfg.Alertmanager = a
	return cfg
}

func cmpOr(v, d int) int {
	if v == 0 {
		return d
	}
	return v
}

func joined(errs []error) string { return errors.Join(errs...).Error() }

func TestAlertmanagerOffByDefaultAndClean(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Alertmanager.Enabled || cfg.Alertmanager.Port != 8062 ||
		cfg.Alertmanager.RateLimit.PerMinute != 60 {
		t.Fatalf("defaults: %+v", cfg.Alertmanager)
	}
	if errs := validateAlertmanager(cfg); len(errs) != 0 {
		t.Fatalf("default config: %v", errs)
	}
}

func TestAlertmanagerEnabledNeedsAToken(t *testing.T) {
	errs := validateAlertmanager(amConfig(Alertmanager{
		Enabled: true, Port: 8062}))
	if !strings.Contains(joined(errs), "alertmanager.token") {
		t.Fatalf("no token: %v", errs)
	}
	errs = validateAlertmanager(amConfig(Alertmanager{
		Enabled: true, Port: 8062, Token: "short"}))
	if !strings.Contains(joined(errs), "at least 24 characters") {
		t.Fatalf("short token: %v", errs)
	}
	errs = validateAlertmanager(amConfig(Alertmanager{
		Enabled: true, Port: 8062, Token: goodToken}))
	if len(errs) != 0 {
		t.Fatalf("good token: %v", errs)
	}
}

func TestAlertmanagerPortMustNotClash(t *testing.T) {
	cfg := amConfig(Alertmanager{Enabled: true, Port: 8060,
		Token: goodToken})
	if !strings.Contains(joined(validateAlertmanager(cfg)), "healthCheck.port") {
		t.Fatal("health port clash not refused")
	}
	cfg = amConfig(Alertmanager{Enabled: true, Port: 8061,
		Token: goodToken})
	cfg.Dashboard.Enabled = true
	if !strings.Contains(joined(validateAlertmanager(cfg)), "dashboard.port") {
		t.Fatal("dashboard port clash not refused")
	}
}

func TestAlertmanagerUnknownLabelKeyWarnsWithKnownList(t *testing.T) {
	cfg := amConfig(Alertmanager{Labels: map[string][]string{
		"namespace": {"k8s_ns"}, "namespce": {"x"}}})
	got := alertmanagerWarnings(cfg)
	if len(got) != 1 || !strings.Contains(got[0], "alertmanager.labels."+
		"namespce") || !strings.Contains(got[0], "statefulset") {
		t.Fatalf("warnings: %v", got)
	}
}

func TestAlertmanagerEnvOverridesFileAndPort(t *testing.T) {
	t.Setenv(alertmanagerEnabledEnv, "true")
	t.Setenv(alertmanagerPortEnv, "9090")
	t.Setenv(alertmanagerTokenEnv, goodToken)
	cfg := DefaultConfig()
	applyEnvironmentOverrides(cfg)
	a := cfg.Alertmanager
	if !a.Enabled || a.Port != 9090 || a.Token != goodToken {
		t.Fatalf("env: %+v", a)
	}
}
