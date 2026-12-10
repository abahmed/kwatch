package config

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Alertmanager configures the Alertmanager receiver: a listener of its
// own that takes the standard Alertmanager webhook and adds each alert
// as evidence to the incident of the workload it names. Pro only and off
// by default.
type Alertmanager struct {
	// Enabled starts the receiver on its own listener. By default, this
	// value is false.
	Enabled bool `yaml:"enabled"`

	// Port is the port to listen on. By default, this value is 8062.
	Port int `yaml:"port"`

	// Token is the bearer token Alertmanager sends. It is required when
	// the receiver is enabled and at least 24 characters. Use
	// ${file:/path} to read it from a mounted Secret;
	// KWATCH_ALERTMANAGER_TOKEN overrides it.
	Token string `yaml:"token"`

	// Labels maps a field to the label names it is read from, replacing
	// that field's defaults. An empty list turns the field off.
	Labels map[string][]string `yaml:"labels"`

	// Namespaces is an optional allowlist. Empty means every namespace
	// kwatch watches.
	Namespaces []string `yaml:"namespaces"`

	// TLS makes kwatch serve TLS on the receiver port itself.
	TLS AlertmanagerTLS `yaml:"tls"`

	// RateLimit bounds the requests per source address.
	RateLimit AlertmanagerRateLimit `yaml:"rateLimit"`
}

// AlertmanagerTLS is the optional certificate pair of the receiver.
type AlertmanagerTLS struct {
	CertFile string `yaml:"certFile"`
	KeyFile  string `yaml:"keyFile"`
}

// AlertmanagerRateLimit bounds the requests per source address.
type AlertmanagerRateLimit struct {
	// PerMinute is the requests allowed per minute per source address.
	// By default, this value is 60.
	PerMinute int `yaml:"perMinute"`
}

// AlertmanagerFields are the fields a label override may name.
var AlertmanagerFields = []string{
	"namespace", "pod", "container", "deployment", "statefulset",
	"daemonset", "job", "cronjob", "node", "service",
}

// MinAlertmanagerToken is the shortest token the receiver accepts.
const MinAlertmanagerToken = 24

// validateAlertmanager checks the receiver settings.
func validateAlertmanager(cfg *Config) []error {
	a := cfg.Alertmanager
	if !a.Enabled {
		return nil
	}
	var errs []error
	switch {
	case strings.TrimSpace(a.Token) == "":
		errs = append(errs, errors.New(
			"alertmanager.token is required when "+
				"alertmanager.enabled is true"))
	case len(strings.TrimSpace(a.Token)) < MinAlertmanagerToken:
		errs = append(errs, fmt.Errorf(
			"alertmanager.token must be at least %d characters",
			MinAlertmanagerToken))
	}
	if !validPort(a.Port) {
		errs = append(errs, errors.New("alertmanager.port must be "+
			"between 1 and 65535 when alertmanager.enabled is true"))
	}
	if cfg.HealthCheck.Enabled && a.Port == cfg.HealthCheck.Port {
		errs = append(errs, errors.New(
			"alertmanager.port must not equal healthCheck.port"))
	}
	if cfg.Dashboard.Enabled && a.Port == cfg.Dashboard.Port {
		errs = append(errs, errors.New(
			"alertmanager.port must not equal dashboard.port"))
	}
	if (a.TLS.CertFile == "") != (a.TLS.KeyFile == "") {
		errs = append(errs, errors.New("alertmanager.tls.certFile "+
			"and alertmanager.tls.keyFile go together"))
	}
	if a.RateLimit.PerMinute < 1 {
		errs = append(errs, errors.New(
			"alertmanager.rateLimit.perMinute must be at least 1"))
	}
	return errs
}

// alertmanagerWarnings names a label override key that is not a field.
func alertmanagerWarnings(cfg *Config) []string {
	known := map[string]bool{}
	for _, f := range AlertmanagerFields {
		known[f] = true
	}
	var unknown []string
	for key := range cfg.Alertmanager.Labels {
		if !known[key] {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	out := make([]string, 0, len(unknown))
	for _, key := range unknown {
		out = append(out, fmt.Sprintf("alertmanager.labels.%s is not "+
			"a field kwatch reads; the fields are %s", key,
			strings.Join(AlertmanagerFields, ", ")))
	}
	return out
}

// cloneAlertmanager detaches the maps and slices of a for the snapshot.
func cloneAlertmanager(a Alertmanager) Alertmanager {
	a.Namespaces = cloneStrings(a.Namespaces)
	if a.Labels != nil {
		labels := make(map[string][]string, len(a.Labels))
		for k, v := range a.Labels {
			labels[k] = cloneStrings(v)
		}
		a.Labels = labels
	}
	return a
}
