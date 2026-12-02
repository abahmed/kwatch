package config

import (
	"strings"
	"testing"
)

func TestUpgraderNotifyProvidersMustBeConfigured(t *testing.T) {
	cfg := &Config{
		Alert:    map[string]map[string]interface{}{"slack": {}},
		Upgrader: Upgrader{NotifyProviders: []string{"slack", "pagerduty"}},
	}

	errs := validateUpgraderProviders(cfg)

	if len(errs) != 1 ||
		!strings.Contains(errs[0].Error(), `"pagerduty"`) ||
		!strings.Contains(errs[0].Error(), "configured: slack") {
		t.Fatalf("errs = %v, want one error naming pagerduty", errs)
	}
}

func TestUpgraderNotifyProvidersEmptyIsValid(t *testing.T) {
	if errs := validateUpgraderProviders(&Config{}); len(errs) != 0 {
		t.Fatalf("errs = %v, want none", errs)
	}
}

func TestUpgraderNotifyProvidersLoadsFromYAML(t *testing.T) {
	cfg := loadConfigText(t,
		"upgrader:\n  notifyProviders: [slack]\nalert:\n  slack: {}\n")
	if got := cfg.Upgrader.NotifyProviders; len(got) != 1 ||
		got[0] != "slack" {
		t.Fatalf("NotifyProviders = %v", got)
	}
}
