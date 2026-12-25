package kube

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// durationPages serves the histogram of one application, counting up
// round by round.
type durationPages struct {
	labels        string
	total, within float64
}

func (p *durationPages) Read(
	context.Context, string, string, string, string,
) ([]byte, bool) {
	name := "http_request_duration_seconds_bucket{" + p.labels
	return []byte(fmt.Sprintf(
		"%sle=\"0.5\"} %g\n%sle=\"1\"} %g\n%sle=\"+Inf\"} %g\n",
		name, p.within, name, p.within, name, p.total)), true
}

// traffic is one minute: requests made and those slower than 1s.
type traffic struct{ requests, slow float64 }

func repeat(n int, t traffic) []traffic {
	var out []traffic
	for range n {
		out = append(out, t)
	}
	return out
}

var (
	fastMinute = traffic{100, 2}
	slowMinute = traffic{100, 80}
)

// latencyHarness runs the round over one scraped pod behind a Service.
type latencyHarness struct {
	model   *inventory.Model
	pages   *durationPages
	round   *TrafficRound
	now     time.Time
	service inventory.EntityID
}

func newLatencyHarness() *latencyHarness {
	h := &latencyHarness{
		model: inventory.NewModel(inventory.Options{}),
		pages: &durationPages{}, now: trafficStart,
		service: inventory.CoreID(KindService, "shop", "orders"),
	}
	put := func(id inventory.EntityID, attrs map[string]inventory.Value) {
		h.model.Apply(inventory.Observation{Kind: inventory.Observed,
			At: trafficStart, Entity: id, Attributes: attrs})
	}
	put(h.service, map[string]inventory.Value{
		AttrSelector: inventory.Text("app=orders")})
	put(inventory.CoreID(KindPod, "shop", "orders-1"),
		map[string]inventory.Value{
			AttrLabels: inventory.Text("app=orders"),
			AttrPodIP:  inventory.Text("10.0.0.7"),
			AttrPhase:  inventory.Text("Running"),
			AttrReady:  inventory.Bool(true),
			AttrScrape: inventory.Text("http 9090 /metrics")})
	h.round = NewTrafficRound(TrafficRoundConfig{Model: h.model,
		Pages: h.pages, Now: func() time.Time { return h.now },
		Submit: func(_ context.Context, o ...inventory.Observation) {
			for _, one := range o {
				h.model.Apply(one)
			}
		}})
	return h
}

func (h *latencyHarness) run(minutes []traffic) {
	for _, m := range minutes {
		h.pages.total += m.requests
		h.pages.within += m.requests - m.slow
		h.round.Round(context.Background())
		h.now = h.now.Add(time.Minute)
	}
}

func (h *latencyHarness) slow() bool {
	_, ok := SlowSince(h.model, h.service)
	return ok
}

func TestLatencyRoundNeedsASustainedChange(t *testing.T) {
	quiet := []traffic{{3, 3}, {0, 0}, {19, 19}}
	for _, tc := range []struct {
		name    string
		minutes []traffic
		want    bool
	}{
		{"sustained", append(repeat(7, fastMinute),
			repeat(5, slowMinute)...), true},
		{"short spike", append(append(repeat(7, fastMinute),
			repeat(4, slowMinute)...), repeat(3, fastMinute)...), false},
		{"always slow", repeat(30, slowMinute), false},
		{"callers wait, so few ask", append(repeat(7, fastMinute),
			repeat(8, traffic{6, 6})...), true},
		{"one pooled window", append(repeat(7, fastMinute),
			repeat(7, traffic{6, 6})...), false},
		{"few requests, some fast", append(repeat(7, fastMinute),
			repeat(30, traffic{6, 5})...), false},
		{"hardly any requests", append(repeat(7, fastMinute),
			repeat(40, traffic{1, 1})...), false},
		{"always few and slow", repeat(40, traffic{6, 6}), false},
		{"few, then fast again", append(append(repeat(7, fastMinute),
			repeat(9, traffic{6, 6})...), fastMinute), false},
		{"quiet night", append(repeat(7, fastMinute),
			repeat(30, quiet[1])...), false},
		{"a quarter slow", append(repeat(7, fastMinute),
			repeat(30, traffic{100, 26})...), false},
		{"recovered", append(append(repeat(7, fastMinute),
			repeat(8, slowMinute)...), fastMinute), false},
		{"traffic stops", append(append(repeat(7, fastMinute),
			repeat(8, slowMinute)...), repeat(12, traffic{})...), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newLatencyHarness()
			h.run(tc.minutes)
			assert.Equal(t, tc.want, h.slow())
		})
	}
}

func TestLatencyRoundIgnoresLongLivedRequests(t *testing.T) {
	h := newLatencyHarness()
	h.pages.labels = `path="/events/stream",`
	h.run(append(repeat(7, fastMinute), repeat(8, slowMinute)...))
	assert.False(t, h.slow())
}

func TestLatencyRoundSkipsACounterReset(t *testing.T) {
	h := newLatencyHarness()
	h.run(append(repeat(7, fastMinute), repeat(4, slowMinute)...))
	// The pod restarts: the first reading after it counts nothing.
	h.pages.total, h.pages.within = 0, 0
	h.run(repeat(1, slowMinute))
	assert.False(t, h.slow())
	h.run(repeat(1, slowMinute))
	require.True(t, h.slow())
}

func TestGatewayLatencyReadsItsHistogram(t *testing.T) {
	const name = "istio_request_duration_milliseconds_bucket"
	line := name + `{reporter="source",destination_service_namespace=` +
		`"shop",destination_service_name="orders",le=`
	body := []byte(line + `"500"} 1` + "\n" + line + `"1000"} 4` + "\n" +
		line + `"+Inf"} 10` + "\n")
	var istio gatewayProduct
	for _, p := range gatewayProducts {
		if p.name == "istio" {
			istio = p
		}
	}
	got := gatewayLatency(istio, body)["shop/orders"]
	assert.Equal(t, latencyCounts{total: 10, within: 4, bound: 1}, got)
}

func TestSlowBoundNeedsABucketNearOneSecond(t *testing.T) {
	_, ok := slowBound([]byte(`h_bucket{le="0.3"} 1`+"\n"+
		`h_bucket{le="5"} 1`+"\n"), "h", 1)
	assert.False(t, ok)
}

// TestSlowCauseMustBeNew: throttling that was there while the requests
// were fast is not what made them slow.
func TestSlowCauseMustBeNew(t *testing.T) {
	throttle := func(h *latencyHarness, pct float64) {
		pod := inventory.CoreID(KindPod, "shop", "orders-1")
		container := inventory.EntityID{Kind: KindContainer,
			Namespace: "shop", Name: "orders-1/app"}
		h.model.Apply(inventory.Observation{Kind: inventory.Observed,
			At: h.now, Entity: container,
			Attributes: map[string]inventory.Value{
				AttrThrottledPct: inventory.Number(pct)}})
		h.model.Apply(inventory.Observation{Kind: inventory.Related,
			At: h.now, Entity: container, Relation: inventory.PartOf,
			Targets: []inventory.EntityID{pod}})
	}
	for name, tc := range map[string]struct {
		before float64
		want   int
	}{
		"throttled only since": {before: 5, want: 1},
		"always throttled":     {before: 80},
	} {
		t.Run(name, func(t *testing.T) {
			h := newLatencyHarness()
			throttle(h, tc.before)
			h.run(repeat(8, fastMinute))
			throttle(h, 80)
			h.run(repeat(6, slowMinute))
			require.True(t, h.slow())
			assert.Len(t, SlowCauses(h.model, h.service), tc.want)
		})
	}
}
