package observe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// route sends a request for an in-cluster Service name to a test
// server, so detection runs without a cluster.
type route map[string]*httptest.Server

func (r route) RoundTrip(req *http.Request) (*http.Response, error) {
	srv, ok := r[req.URL.Hostname()+":"+req.URL.Port()]
	if !ok {
		return nil, &url.Error{Op: "dial", Err: http.ErrServerClosed}
	}
	target, _ := url.Parse(srv.URL)
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host = "http", target.Host
	return http.DefaultTransport.RoundTrip(req)
}

func answer(status int, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			w.Write([]byte(body))
		}))
}

func detector(
	cfg Config, services []Service, routes route,
) *Detector {
	now := t0
	d := NewDetector(cfg, func() []Service { return services },
		func() time.Time { return now })
	return d.WithHTTPClient(&http.Client{Transport: routes})
}

func TestDetectFindsServicesAndValidatesThem(t *testing.T) {
	prom := answer(200, `{"status":"success"}`)
	loki := answer(200, `{"status":"success","data":["k8s_namespace_name",`+
		`"k8s_pod_name"]}`)
	defer prom.Close()
	defer loki.Close()
	d := detector(Config{}, []Service{
		{"monitoring", "prometheus-operated", []int{9090}, ""},
		{"logging", "loki-gateway", []int{80}, ""},
		{"shop", "api", []int{80}, ""},
	}, route{"prometheus-operated.monitoring.svc:9090": prom,
		"loki-gateway.logging.svc:80": loki})

	d.Refresh(context.Background())

	assert.NotNil(t, d.Metrics())
	logs, scheme := d.Logs()
	assert.NotNil(t, logs)
	assert.Equal(t, "k8s_pod_name", scheme.Pod)
	assert.Equal(t, []Tool{{ToolMetrics, StateRead},
		{ToolLogs, StateRead}}, d.Tools())
}

func TestDetectNeverGuessesAuth(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			sent = r.Header.Get("Authorization") +
				r.Header.Get("X-Scope-OrgID")
			w.WriteHeader(http.StatusUnauthorized)
		}))
	defer srv.Close()
	d := detector(Config{}, []Service{
		{"monitoring", "prometheus-operated", []int{9090}, ""}},
		route{"prometheus-operated.monitoring.svc:9090": srv})

	d.Refresh(context.Background())

	assert.Nil(t, d.Metrics(), "a backend that needs auth is not read")
	assert.Equal(t, []Tool{{ToolMetrics, StateNeedsConfig}}, d.Tools())
	assert.Empty(t, sent)
}

func TestDetectPrefersAReadableCandidate(t *testing.T) {
	locked := answer(403, ``)
	open := answer(200, `{"status":"success"}`)
	defer locked.Close()
	defer open.Close()
	d := detector(Config{}, []Service{
		{"a", "prometheus-operated", []int{9090}, ""},
		{"b", "thanos-query", []int{10902}, ""},
	}, route{"prometheus-operated.a.svc:9090": locked,
		"thanos-query.b.svc:10902": open})

	d.Refresh(context.Background())

	assert.Equal(t, "thanos-query.b.svc:10902",
		d.Metrics().Endpoint().URL[len("http://"):])
	assert.Equal(t, StateRead, d.Tools()[0].State)
}

func TestDetectUsesTheConfiguredURLAndReportsItsState(t *testing.T) {
	srv := answer(401, ``)
	defer srv.Close()
	cfg := Config{Metrics: Endpoint{URL: srv.URL, Tenant: "t"}}
	searched := map[Kind]bool{}
	d := NewDetector(cfg, func() []Service {
		searched[KindMetrics] = true
		return nil
	}, func() time.Time { return t0 })

	d.Refresh(context.Background())

	assert.Equal(t, []Tool{{ToolMetrics, StateNeedsConfig}}, d.Tools())
	assert.True(t, searched[KindMetrics],
		"only the kind without a URL is searched for: the logs")
	assert.Equal(t, srv.URL, d.configured(KindMetrics).URL)
}

func TestDetectListsNothingWhenNothingIsThere(t *testing.T) {
	d := detector(Config{}, []Service{{"shop", "api", []int{80}, ""}}, route{})
	d.Refresh(context.Background())
	assert.Empty(t, d.Tools())
	assert.Nil(t, d.Metrics())
	_, err := d.QueryRange(context.Background(), "up", t0, t0,
		time.Minute)
	assert.ErrorIs(t, err, ErrUnavailable)
}

func TestDetectRefreshWaitsForItsLifetime(t *testing.T) {
	now, rounds := t0, 0
	d := NewDetector(Config{}, func() []Service {
		rounds++
		return nil
	}, func() time.Time { return now })

	d.Refresh(context.Background())
	first := rounds
	now = now.Add(d.ttl - time.Second)
	d.Refresh(context.Background())
	assert.Equal(t, first, rounds, "still fresh")

	now = now.Add(2 * time.Second)
	d.Refresh(context.Background())
	assert.Greater(t, rounds, first, "expired")
}

func TestDetectLogsNeedKnownLabels(t *testing.T) {
	loki := answer(200, `{"status":"success","data":["job","host"]}`)
	defer loki.Close()
	d := detector(Config{}, []Service{{"l", "loki", []int{3100}, ""}},
		route{"loki.l.svc:3100": loki})
	d.Refresh(context.Background())
	c, _ := d.Logs()
	assert.Nil(t, c, "streams cannot be selected without pod labels")

	d = detector(Config{Labels: LabelScheme{Namespace: "ns", Pod: "p"}},
		[]Service{{"l", "loki", []int{3100}, ""}},
		route{"loki.l.svc:3100": loki})
	d.Refresh(context.Background())
	c, scheme := d.Logs()
	require.NotNil(t, c)
	assert.Equal(t, "p", scheme.Pod)
}

func TestVictoriaMetricsClusterGetsItsPrefix(t *testing.T) {
	d := detector(Config{}, []Service{{"vm", "vmselect-main", []int{8481}, ""}},
		route{})
	got := d.nominated(KindMetrics)
	require.Len(t, got, 1)
	assert.Equal(t, "/select/0/prometheus", got[0].Prefix)
}

func TestNominatedIsBounded(t *testing.T) {
	var svcs []Service
	for i := 0; i < 20; i++ {
		svcs = append(svcs, Service{string(rune('a' + i)),
			"prometheus-operated", []int{9090}, ""})
	}
	d := detector(Config{}, svcs, route{})
	assert.Len(t, d.nominated(KindMetrics), maxProbes)
}
