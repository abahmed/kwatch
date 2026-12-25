package config

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/abahmed/kwatch/internal/provider/catalog"
)

// retiredWebhookWarnings flags the Microsoft Teams connector addresses
// that Microsoft retired in May 2026. Nothing reaches the channel through
// them. The address is a secret, so only the setting is named.
func retiredWebhookWarnings(cfg *Config) []string {
	var warnings []string
	for name, settings := range cfg.Alert {
		provider := catalog.TypeOf(name)
		if provider != "teams" && provider != "teamsworkflow" {
			continue
		}
		webhook, _ := settings["webhook"].(string)
		if teamsConnector(webhook) {
			warnings = append(warnings, fmt.Sprintf(
				"alert.%s.webhook is an Office 365 connector address, "+
					"which Microsoft retired in May 2026: alerts sent there "+
					"do not arrive. Create a webhook in the Teams "+
					"Workflows app and use its address.", name))
		}
	}
	sort.Strings(warnings)
	return warnings
}

// teamsConnector reports an address of the retired connectors.
func teamsConnector(webhook string) bool {
	u, err := url.Parse(webhook)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return strings.HasSuffix(host, ".webhook.office.com") ||
		host == "outlook.office.com" && strings.HasPrefix(u.Path, "/webhook")
}
