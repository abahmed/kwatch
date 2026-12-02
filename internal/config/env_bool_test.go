package config

import (
	"strings"
	"testing"
)

func TestParseEnvBool(t *testing.T) {
	tests := []struct {
		in         string
		value, set bool
		bad        bool
	}{
		{"", false, false, false}, {"  ", false, false, false},
		{"true", true, true, false}, {"TRUE", true, true, false},
		{"1", true, true, false}, {"on", true, true, false},
		{"Yes", true, true, false}, {"false", false, true, false},
		{"0", false, true, false}, {"OFF", false, true, false},
		{" no ", false, true, false}, {"flase", false, false, true},
		{"2", false, false, true}, {"enabled", false, false, true},
	}
	for _, tc := range tests {
		value, set, err := ParseEnvBool("X", tc.in)
		if (err != nil) != tc.bad || value != tc.value || set != tc.set {
			t.Errorf("%q = (%v, %v, %v)", tc.in, value, set, err)
		}
	}
}

func TestEnvironmentAcceptsOnOffYesNo(t *testing.T) {
	t.Setenv(watchSecretsEnv, "off")
	t.Setenv(crdEnabledEnv, "yes")
	cfg := loadConfigText(t, "watch:\n  secrets: true\n")
	if cfg.Runtime.Application().WatchSecrets {
		t.Fatal("KWATCH_WATCH_SECRETS=off must turn Secrets off")
	}
	if !cfg.Runtime.Lifecycle().CRDEnabled() {
		t.Fatal("KWATCH_CRD_ENABLED=yes must enable the overlay")
	}
}

func TestResyncSecondsMinimum(t *testing.T) {
	for _, tc := range []struct {
		seconds int
		ok      bool
	}{{0, true}, {30, true}, {300, true}, {1, false}, {29, false},
		{-1, false}} {
		cfg := DefaultConfig()
		cfg.ResyncSeconds = tc.seconds
		bad := false
		for _, err := range Validate(cfg) {
			bad = bad || strings.Contains(err.Error(), "resyncSeconds")
		}
		if bad == tc.ok {
			t.Errorf("resyncSeconds %d: rejected=%v", tc.seconds, bad)
		}
	}
}

func TestLogFormatterMustBeTextOrJSON(t *testing.T) {
	for format, ok := range map[string]bool{
		"": true, "text": true, "json": true, "JSON": true,
		"yaml": false, "jsno": false,
	} {
		cfg := DefaultConfig()
		cfg.App.LogFormatter = format
		bad := false
		for _, err := range Validate(cfg) {
			bad = bad || strings.Contains(err.Error(), "logFormatter")
		}
		if bad == ok {
			t.Errorf("logFormatter %q: rejected=%v", format, bad)
		}
	}
}

func TestRedactEntropyEnvironmentOverridesFile(t *testing.T) {
	c := DefaultConfig()
	t.Setenv(redactEntropyEnv, "off")
	applyEnvironmentOverrides(c)
	if c.Redact.Entropy {
		t.Fatal("KWATCH_REDACT_ENTROPY=off must turn entropy off")
	}
}

func TestValidateRefusesBadRedactPattern(t *testing.T) {
	c := DefaultConfig()
	c.Redact.ExtraPatterns = []RedactPattern{{Name: "bad", Pattern: "("}}
	if errs := validateRedact(c); len(errs) != 1 {
		t.Fatalf("want one error, got %v", errs)
	}
	c.Redact.ExtraPatterns = []RedactPattern{{Pattern: `(x_)\S+`}}
	if errs := validateRedact(c); len(errs) != 0 {
		t.Fatalf("good pattern refused: %v", errs)
	}
}
