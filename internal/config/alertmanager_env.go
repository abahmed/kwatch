package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// The chart's Alertmanager values reach kwatch through the environment,
// so they hold even when config.yaml comes from an operator Secret that
// never mentions the receiver.
const (
	alertmanagerEnabledEnv = "KWATCH_ALERTMANAGER_ENABLED"
	alertmanagerPortEnv    = "KWATCH_ALERTMANAGER_PORT"
	alertmanagerTokenEnv   = "KWATCH_ALERTMANAGER_TOKEN"
)

// applyAlertmanagerEnv applies the receiver port and token. A port that
// does not parse is a warning and the file's setting stays.
func applyAlertmanagerEnv(c *Config) {
	if raw := strings.TrimSpace(os.Getenv(alertmanagerPortEnv)); raw != "" {
		port, err := strconv.Atoi(raw)
		if err != nil {
			c.envWarnings = append(c.envWarnings, fmt.Sprintf(
				"%s=%q is not a port; the file's alertmanager.port "+
					"stays", alertmanagerPortEnv, raw))
		} else {
			c.Alertmanager.Port = port
		}
	}
	if v := strings.TrimSpace(os.Getenv(alertmanagerTokenEnv)); v != "" {
		c.Alertmanager.Token = v
	}
}
