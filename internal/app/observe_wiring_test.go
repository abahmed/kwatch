package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/health"
)

func TestServicePortNumbers(t *testing.T) {
	tests := []struct {
		text string
		want []int
	}{
		{"9090/TCP->9090", []int{9090}},
		{"80/TCP->8080, 443/TCP->8443", []int{80, 443}},
		{"", nil},
		{"http/TCP->80", nil},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, servicePortNumbers(tt.text), tt.text)
	}
}

func TestObserveConfigCarriesEndpointsAndLabels(t *testing.T) {
	cfg := config.Observability{
		Metrics: config.ObservabilityBackend{URL: "http://p",
			PathPrefix: "/prometheus", Tenant: "t", TokenFile: "/tok"},
		Logs: config.ObservabilityLogs{URL: "http://l",
			Labels: config.ObservabilityLabels{Namespace: "ns", Pod: "p"}},
	}
	got := observeConfig(cfg)
	assert.Equal(t, "/prometheus", got.Metrics.Prefix)
	assert.Equal(t, "/tok", got.Metrics.TokenFile)
	assert.Equal(t, "http://l", got.Logs.URL)
	assert.Equal(t, "p", got.Labels.Pod)
}

func TestCoverageListsTheBackendsBesideTheTools(t *testing.T) {
	sink := &fakeCoverageSink{}
	p := coveragePublisher{sink: sink, typed: fakeTypedCoverage{},
		dynamic: fakeDynamicCoverage{},
		extraTools: func() []health.CoverageTool {
			return []health.CoverageTool{
				{Name: "Prometheus API", State: "needs_config"}}
		}}
	summary, ok := p.publish()
	assert.True(t, ok)
	assert.Equal(t, []health.CoverageTool{
		{Name: "Prometheus API", State: "needs_config"}}, summary.Tools)
}
