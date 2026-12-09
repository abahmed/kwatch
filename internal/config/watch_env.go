package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// watchSecretsEnv lets the Helm chart turn Secret watching off even when
// the operator supplies config.yaml in their own Secret, so the
// configuration always matches the RBAC the chart rendered. It can only
// turn watching off, never on.
const watchSecretsEnv = "KWATCH_WATCH_SECRETS"

// watchConfigMapsEnv is the ConfigMap twin of watchSecretsEnv: the chart
// turns ConfigMap watching off through it, never on.
const watchConfigMapsEnv = "KWATCH_WATCH_CONFIGMAPS"

// crdEnabledEnv carries the chart's config.crd.enabled value. The chart
// installs the KwatchConfig CRD and its RBAC, and config.yaml may come from
// an operator Secret that never mentions crd, so the chart value wins in
// both directions.
const crdEnabledEnv = "KWATCH_CRD_ENABLED"

// redactEntropyEnv turns entropy redaction on or off; the installer can
// write it. It wins over redact.entropy in the file.
const redactEntropyEnv = "KWATCH_REDACT_ENTROPY"

// telemetryEnv turns adoption telemetry off; internal/app also reads it
// when it decides whether to send the heartbeat.
const telemetryEnv = "KWATCH_TELEMETRY"

// licenseKeyEnv carries the license key, typically from a Secret. It wins
// over license.key in the file.
const licenseKeyEnv = "KWATCH_LICENSE_KEY"

// ParseEnvBool reads a boolean environment value. It accepts what
// strconv.ParseBool accepts plus on/off and yes/no, in any letter case.
// set is false for an empty (or all-space) value; err is set for any
// other text, so a typo is reported instead of silently ignored.
func ParseEnvBool(name, raw string) (value, set bool, err error) {
	text := strings.ToLower(strings.TrimSpace(raw))
	switch text {
	case "":
		return false, false, nil
	case "on", "yes":
		return true, true, nil
	case "off", "no":
		return false, true, nil
	}
	parsed, err := strconv.ParseBool(text)
	if err != nil {
		return false, false, fmt.Errorf(
			"%s=%q is not a boolean: use true/false, on/off, yes/no or 1/0",
			name, raw)
	}
	return parsed, true, nil
}

// clusterCheckinsEnv used to turn the removed Pro cluster check-ins off.
// It is ignored; setting it only logs a deprecation notice.
const clusterCheckinsEnv = "KWATCH_CLUSTER_CHECKINS"

// metricsTokenEnv is the chart's way to pass the /metrics bearer token
// from a Secret; it wins over healthCheck.metricsToken.
const metricsTokenEnv = "KWATCH_METRICS_TOKEN"

// applyEnvironmentOverrides applies the deployment environment. It runs
// after config.yaml and again after a KwatchConfig overlay, so an overlay
// can never turn on something the deployment turned off.
//
// A boolean that does not parse is a warning, never a startup failure: a
// typo in an environment variable must not stop monitoring. The value is
// ignored, and it is never read as "on": KWATCH_TELEMETRY switches
// off, KWATCH_WATCH_SECRETS stops the Secret
// watch, and KWATCH_CRD_ENABLED keeps the file's setting.
func applyEnvironmentOverrides(c *Config) {
	c.envWarnings = nil
	for _, rule := range envRules {
		value, set, err := ParseEnvBool(rule.name, os.Getenv(rule.name))
		if err != nil {
			c.envWarnings = append(c.envWarnings, fmt.Sprintf(
				"%s=%q is not a boolean (use true/false, on/off, "+
					"yes/no or 1/0); it is ignored and %s",
				rule.name, os.Getenv(rule.name), rule.onInvalid))
			if rule.invalid != nil {
				rule.invalid(c)
			}
			continue
		}
		if set {
			rule.apply(c, value)
		}
	}
	applyDashboardEnv(c)
	applyAlertmanagerEnv(c)
	if v := strings.TrimSpace(os.Getenv(metricsTokenEnv)); v != "" {
		c.HealthCheck.MetricsToken = v
	}
	if key := os.Getenv(licenseKeyEnv); strings.TrimSpace(key) != "" {
		c.License.Key = key
	}
}

// envRule is one boolean environment variable: what a valid value does
// and what an invalid one falls back to.
type envRule struct {
	name      string
	apply     func(c *Config, value bool)
	invalid   func(c *Config)
	onInvalid string
}

var envRules = []envRule{
	{
		name: watchSecretsEnv,
		// The environment can only turn Secret watching off.
		apply: func(c *Config, value bool) {
			if !value {
				c.Watch.Secrets = false
			}
		},
		invalid:   func(c *Config) { c.Watch.Secrets = false },
		onInvalid: "kwatch does not watch Secrets",
	},
	{
		name: watchConfigMapsEnv,
		// The environment can only turn ConfigMap watching off.
		apply: func(c *Config, value bool) {
			if !value {
				c.Watch.ConfigMaps = false
			}
		},
		invalid:   func(c *Config) { c.Watch.ConfigMaps = false },
		onInvalid: "kwatch does not watch ConfigMaps",
	},
	{
		name:      crdEnabledEnv,
		apply:     func(c *Config, value bool) { c.CrdConfig.Enabled = value },
		onInvalid: "the file's crd.enabled setting stays",
	},
	{
		name: dashboardEnabledEnv,
		apply: func(c *Config, value bool) {
			c.Dashboard.Enabled = value
		},
		onInvalid: "the file's dashboard.enabled setting stays",
	},
	{
		name: alertmanagerEnabledEnv,
		apply: func(c *Config, value bool) {
			c.Alertmanager.Enabled = value
		},
		onInvalid: "the file's alertmanager.enabled setting stays",
	},
	{
		name: redactEntropyEnv,
		apply: func(c *Config, value bool) {
			c.Redact.Entropy = value
		},
		onInvalid: "the file's redact.entropy setting stays",
	},
	{
		name: telemetryEnv,
		apply: func(c *Config, value bool) {
			if !value {
				c.Telemetry.Enabled = false
			}
		},
		invalid:   func(c *Config) { c.Telemetry.Enabled = false },
		onInvalid: "adoption telemetry is off",
	},
}
