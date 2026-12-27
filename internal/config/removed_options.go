package config

import (
	"fmt"
	"os"

	"github.com/abahmed/kwatch/internal/provider/catalog"
)

// removedProviderOptions lists provider options that no longer change
// incident messages. They are ignored, not rejected, for one release so an
// upgrade does not fail on a config that used to load.
var removedProviderOptions = map[string][]string{
	"slack":      {"title", "text"},
	"discord":    {"title", "text"},
	"mattermost": {"title", "text"},
	"opsgenie":   {"title", "text"},
	"matrix":     {"title", "text"},
	"teams":      {"text"},
	"rocketchat": {"text"},
	"googlechat": {"text"},
}

// removedCheckinsNotice is logged when the removed cluster check-ins are
// still configured, in the file or the environment.
const removedCheckinsNotice = "clusterCheckins and " +
	"KWATCH_CLUSTER_CHECKINS are deprecated and ignored: kwatch no " +
	"longer sends cluster check-ins. Remove them."

// unusedSettings lists the settings of earlier releases that kwatch still
// accepts and no longer uses, with whether cfg or the environment sets
// each one.
func unusedSettings(cfg *Config) []string {
	settings := []struct {
		name string
		set  bool
	}{
		{"telemetry.enabled", cfg.Telemetry.Enabled != nil},
		{telemetryEnv, os.Getenv(telemetryEnv) != ""},
		{"app.communityProvider", cfg.App.CommunityProvider != nil},
		{"app.hideProHints", cfg.App.HideProHints != nil},
	}
	var names []string
	for _, setting := range settings {
		if setting.set {
			names = append(names, setting.name)
		}
	}
	return names
}

// removedOptionWarnings reports each removed option that is still set, in a
// stable order. Warnings runs once at startup, so each is logged once.
func removedOptionWarnings(cfg *Config) []string {
	var warnings []string
	if cfg.ClusterCheckins != nil || os.Getenv(clusterCheckinsEnv) != "" {
		warnings = append(warnings, removedCheckinsNotice)
	}
	for _, name := range unusedSettings(cfg) {
		warnings = append(warnings,
			name+" is no longer used and is ignored")
	}
	for _, name := range sortedProviderNames(cfg) {
		settings := cfg.Alert[name]
		for _, option := range removedProviderOptions[catalog.TypeOf(
			name)] {
			if _, set := settings[option]; set {
				warnings = append(warnings, fmt.Sprintf(
					"alert.%s.%s is deprecated and ignored: incident "+
						"messages are written by kwatch. Remove it.",
					name, option))
			}
		}
	}
	return warnings
}
