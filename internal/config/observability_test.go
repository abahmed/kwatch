package config

import (
	"strings"
	"testing"
)

func TestObservabilityValidation(t *testing.T) {
	tests := []struct {
		name string
		set  func(*Observability)
		want string
	}{
		{"default is clean", func(*Observability) {}, ""},
		{"valid", func(o *Observability) {
			o.Metrics = ObservabilityBackend{
				URL: "http://prometheus.monitoring.svc:9090"}
			o.Logs.URL, o.Logs.PathPrefix = "https://loki:3100", "/loki"
		}, ""},
		{"not http", func(o *Observability) {
			o.Metrics.URL = "ftp://prometheus"
		}, "observability.metrics.url"},
		{"credentials in the URL", func(o *Observability) {
			o.Logs.URL = "http://user:pass@loki:3100"
		}, "observability.logs.url must not hold credentials"},
		{"prefix without slash", func(o *Observability) {
			o.Metrics.PathPrefix = "prometheus"
		}, "observability.metrics.pathPrefix"},
		{"half a label override", func(o *Observability) {
			o.Logs.Labels.Pod = "pod"
		}, "namespace and pod go together"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tt.set(&cfg.Observability)
			errs := validateObservability(cfg)
			if tt.want == "" {
				if len(errs) != 0 {
					t.Fatalf("unexpected: %v", errs)
				}
				return
			}
			if !strings.Contains(joined(errs), tt.want) {
				t.Fatalf("errors %v lack %q", errs, tt.want)
			}
		})
	}
}

func TestObservabilityIsInTheRuntimeSnapshot(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Observability.Metrics.URL = "http://prom:9090"
	got := CompileRuntimeConfig(cfg).Lifecycle().Observability()
	if got.Metrics.URL != "http://prom:9090" || got.Disabled {
		t.Fatalf("snapshot = %+v", got)
	}
}
