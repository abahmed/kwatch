package investigate

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

// probe is one way to measure a signal of a workload's pods. The first
// query of a signal that returns data decides it; the rest are the
// fallbacks of products that name the same thing differently.
type probe struct {
	signal string
	// build makes the PromQL of the pods selected by sel, a label
	// matcher body such as `namespace="shop",pod=~"a|b"`.
	build func(sel string) string
	// bound is the value from which the signal is saturated: a ratio
	// for most, seconds for latency, restarts for restarts. noisy is
	// judged against the same bound in the baseline.
	bound float64
	// factor is how many times the baseline's peak the window's must
	// be, so a signal that merely drifts up is not saturation.
	factor float64
}

// The bounds of each signal. They are deliberately high: a signal that
// is only somewhat busy is not evidence of a cause.
const (
	errorRatioBound  = 0.05
	latencyBound     = 0.5
	throttleBound    = 0.25
	memoryBound      = 0.9
	connectionsBound = 0.9
	restartsBound    = 3
)

// httpCounters are the request counters read when present: the name of
// the counter and the label that carries the status class.
var httpCounters = []struct{ metric, label string }{
	{"http_requests_total", "code"},
	{"http_requests_total", "status"},
	{"http_server_requests_seconds_count", "status"},
}

// httpHistograms are the request duration histograms read when present.
var httpHistograms = []string{"http_request_duration_seconds_bucket",
	"http_server_requests_seconds_bucket"}

// connectionsUsed and connectionsMax are the generic shapes of the
// connection gauges exporters expose: "<x>_connected_clients",
// "<x>_threads_connected", "<x>_max_connections" and so on. No product
// is named; a pair that matches nothing reads nothing.
const (
	connectionsUsed = ".+_(current_connections|connections_current|" +
		"open_connections|connected_clients|threads_connected|" +
		"connections_active|connections_in_use)"
	connectionsMax = ".+_(max_connections|maxclients|max_clients|" +
		"connections_max)"
)

// probeSet is every probe in the order they are tried per signal.
func probeSet() []probe {
	var out []probe
	for _, c := range httpCounters {
		out = append(out, probe{signal: kube.SignalErrors,
			build: errorRatio(c.metric, c.label),
			bound: errorRatioBound, factor: 3})
	}
	for _, h := range httpHistograms {
		out = append(out, probe{signal: kube.SignalLatency,
			build: p95Latency(h), bound: latencyBound, factor: 3})
	}
	return append(out, resourceProbes()...)
}

// resourceProbes are the signals every pod has, from cAdvisor,
// kube-state-metrics and the process collector of the client libraries.
func resourceProbes() []probe {
	return []probe{
		{signal: kube.SignalThrottle, build: throttleRatio,
			bound: throttleBound, factor: 3},
		{signal: kube.SignalMemory, build: memoryShare,
			bound: memoryBound, factor: 1.2},
		{signal: kube.SignalConnections, build: connectionShare,
			bound: connectionsBound, factor: 1.2},
		{signal: kube.SignalConnections, build: descriptorShare,
			bound: connectionsBound, factor: 1.2},
		{signal: kube.SignalRestarts, build: restartCount,
			bound: restartsBound, factor: 3},
	}
}

func errorRatio(metric, label string) func(string) string {
	return func(sel string) string {
		return "(sum(rate(" + metric + "{" + sel + "," + label +
			`=~"5.."}[2m])) or vector(0)) / sum(rate(` + metric + "{" +
			sel + "}[2m]))"
	}
}

func p95Latency(metric string) func(string) string {
	return func(sel string) string {
		return "histogram_quantile(0.95, sum by (le)(rate(" + metric +
			"{" + sel + "}[2m])))"
	}
}

func throttleRatio(sel string) string {
	c := "{" + sel + `,container!="",container!="POD"}[2m]`
	return "sum(rate(container_cpu_cfs_throttled_periods_total" + c +
		")) / sum(rate(container_cpu_cfs_periods_total" + c + "))"
}

func memoryShare(sel string) string {
	const by = "max by (namespace,pod,container)"
	return "max(" + by + "(container_memory_working_set_bytes{" + sel +
		`,container!="",container!="POD"}) / on (namespace,pod,container) ` +
		by + `(kube_pod_container_resource_limits{` + sel +
		`,resource="memory"}))`
}

func connectionShare(sel string) string {
	return `max({__name__=~"` + connectionsUsed + `",` + sel + "}) / " +
		`max({__name__=~"` + connectionsMax + `",` + sel + "})"
}

func descriptorShare(sel string) string {
	return "max(process_open_fds{" + sel + "} / process_max_fds{" + sel + "})"
}

func restartCount(sel string) string {
	return "sum(increase(kube_pod_container_status_restarts_total{" + sel +
		"}[5m]))"
}

// podSelector selects the pods of one namespace by name.
func podSelector(ns string, pods []string) string {
	quoted := make([]string, len(pods))
	for i, p := range pods {
		quoted[i] = regexp.QuoteMeta(p)
	}
	return "namespace=" + observe.QuoteLabel(ns) + ",pod=~" +
		observe.QuoteLabel(strings.Join(quoted, "|"))
}
