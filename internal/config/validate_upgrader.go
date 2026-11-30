package config

import (
	"fmt"
	"sort"
	"strings"
)

// validateUpgraderProviders rejects an upgrader.notifyProviders entry that
// names no configured alert provider: the notice would silently go nowhere.
func validateUpgraderProviders(cfg *Config) []error {
	var errs []error
	for i, name := range cfg.Upgrader.NotifyProviders {
		if _, ok := cfg.Alert[name]; ok {
			continue
		}
		errs = append(errs, fmt.Errorf(
			"upgrader.notifyProviders[%d] names %q, which is not a "+
				"configured alert provider (configured: %s)",
			i, name, configuredProviders(cfg)))
	}
	return errs
}

// configuredProviders lists the alert provider names, sorted.
func configuredProviders(cfg *Config) string {
	names := make([]string, 0, len(cfg.Alert))
	for name := range cfg.Alert {
		names = append(names, name)
	}
	if len(names) == 0 {
		return "none"
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}
