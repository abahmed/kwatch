package config

import (
	"errors"
	"net/url"
	"strings"
)

// Observability tells kwatch where the metrics and the logs of the
// cluster are, so an incident can show memory and CPU history and the
// logs of pods that are gone. Pro only. With no URL set, kwatch looks
// for the usual Services (Prometheus, Thanos, VictoriaMetrics, Loki) by
// name and well-known selector labels and reads one only when its query
// API answers without credentials; a backend that
// asks for them is listed as needing configuration. Every read is
// bounded and read-only.
type Observability struct {
	// Disabled turns off both the detection and every read. Default
	// false.
	Disabled bool `yaml:"disabled"`

	// Metrics is a Prometheus-compatible API: Prometheus, Thanos,
	// Mimir, Cortex or VictoriaMetrics.
	Metrics ObservabilityBackend `yaml:"metrics"`

	// Logs is a Loki API.
	Logs ObservabilityLogs `yaml:"logs"`
}

// ObservabilityBackend is where one backend is and how to reach it.
type ObservabilityBackend struct {
	// URL is the base address, such as
	// http://prometheus.monitoring.svc:9090. Empty looks for the
	// backend in the cluster.
	URL string `yaml:"url"`

	// PathPrefix is the path before the API, such as /prometheus for
	// Mimir.
	PathPrefix string `yaml:"pathPrefix"`

	// Tenant is sent as the X-Scope-OrgID header (Mimir, Cortex, Loki).
	Tenant string `yaml:"tenant"`

	// TokenFile is the path of a mounted file holding a bearer token.
	// It is read on every request, so a rotated token is picked up.
	TokenFile string `yaml:"tokenFile"`
}

// ObservabilityLogs is the log backend and how its streams are labelled.
type ObservabilityLogs struct {
	// URL, PathPrefix, Tenant and TokenFile are those of
	// ObservabilityBackend, for a Loki API.
	URL        string `yaml:"url"`
	PathPrefix string `yaml:"pathPrefix"`
	Tenant     string `yaml:"tenant"`
	TokenFile  string `yaml:"tokenFile"`

	// Labels overrides the label names kwatch finds on its own
	// (namespace, pod, container or the k8s_* names). Namespace and pod
	// must both be set for the override to apply.
	Labels ObservabilityLabels `yaml:"labels"`
}

// Backend is the endpoint part of the log settings.
func (l ObservabilityLogs) Backend() ObservabilityBackend {
	return ObservabilityBackend{URL: l.URL, PathPrefix: l.PathPrefix,
		Tenant: l.Tenant, TokenFile: l.TokenFile}
}

// ObservabilityLabels name the stream labels of a pod's logs.
type ObservabilityLabels struct {
	Namespace string `yaml:"namespace"`
	Pod       string `yaml:"pod"`
	Container string `yaml:"container"`
}

// validateObservability checks the endpoints: an http(s) URL without
// credentials, a path prefix that starts with a slash.
func validateObservability(cfg *Config) []error {
	var errs []error
	for name, b := range map[string]ObservabilityBackend{
		"observability.metrics": cfg.Observability.Metrics,
		"observability.logs":    cfg.Observability.Logs.Backend(),
	} {
		errs = append(errs, validateBackend(name, b)...)
	}
	l := cfg.Observability.Logs.Labels
	if (l.Namespace == "") != (l.Pod == "") {
		errs = append(errs, errors.New("observability.logs.labels: "+
			"namespace and pod go together"))
	}
	return errs
}

func validateBackend(name string, b ObservabilityBackend) []error {
	var errs []error
	if b.URL != "" {
		u, err := url.Parse(b.URL)
		switch {
		case err != nil || u.Host == "" ||
			(u.Scheme != "http" && u.Scheme != "https"):
			errs = append(errs, errors.New(name+
				".url must be an http or https URL"))
		case u.User != nil:
			errs = append(errs, errors.New(name+
				".url must not hold credentials; use tokenFile"))
		}
	}
	if b.PathPrefix != "" && !strings.HasPrefix(b.PathPrefix, "/") {
		errs = append(errs, errors.New(name+
			".pathPrefix must start with /"))
	}
	return errs
}
