package observe

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestSummaryNamesWhatWasFound(t *testing.T) {
	d := NewDetector(Config{}, nil, time.Now)
	assert.Empty(t, d.Summary(), "nothing before the first refresh")
	d.checked = time.Unix(1, 0)
	d.found = map[Kind]Found{KindMetrics: {Kind: KindMetrics,
		State: StateRead, Endpoint: Endpoint{
			URL: "http://prometheus-server.monitoring.svc:80"}}}
	assert.Equal(t, "metrics: monitoring/prometheus-server; "+
		"logs: none found", d.Summary())
	d.found[KindLogs] = Found{Kind: KindLogs, State: StateNeedsConfig,
		Endpoint: Endpoint{URL: "https://loki.example.com"}}
	assert.Equal(t, "metrics: monitoring/prometheus-server; "+
		"logs: loki.example.com (needs_config)", d.Summary())
}
