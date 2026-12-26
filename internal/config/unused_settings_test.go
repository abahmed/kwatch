package config

import (
	"os"
	"strings"
	"testing"
)

const unusedSettingsYAML = "telemetry:\n  enabled: true\n" +
	"app:\n  communityProvider: slack prod\n  hideProHints: false\n"

func unusedNotices(cfg *Config) []string {
	var out []string
	for _, warning := range Warnings(cfg) {
		if strings.HasSuffix(warning, " is no longer used and is ignored") {
			out = append(out, warning)
		}
	}
	return out
}

func TestUnusedSettingsLoadWithOneNoticeEach(t *testing.T) {
	t.Setenv(telemetryEnv, "not a boolean")
	cfg := loadConfigText(t, unusedSettingsYAML)

	notices := unusedNotices(cfg)
	if len(notices) != 4 {
		t.Fatalf("one line per setting, got %q", notices)
	}
	for i, name := range []string{"telemetry.enabled", telemetryEnv,
		"app.communityProvider", "app.hideProHints"} {
		if !strings.HasPrefix(notices[i], name+" ") {
			t.Fatalf("notice %d = %q, want %s", i, notices[i], name)
		}
	}
	if len(Warnings(cfg)) != 4 {
		t.Fatalf("nothing else is wrong: %q", Warnings(cfg))
	}
	if errs := Validate(cfg); errs != nil {
		t.Fatalf("an ignored setting is not validated: %v", errs)
	}
}

func TestUnusedSettingsStaySilentWhenUnset(t *testing.T) {
	_ = os.Unsetenv(telemetryEnv)
	if got := unusedNotices(loadConfigText(t, "{}\n")); len(got) != 0 {
		t.Fatalf("notices without the settings: %q", got)
	}
}
