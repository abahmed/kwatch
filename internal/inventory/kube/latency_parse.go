package kube

import (
	"math"
	"strconv"
	"strings"
)

// Request durations are read from the standard histograms a gateway or
// an application publishes: of all requests, how many took longer than
// one bucket bound. The bound is the first bucket at or above
// slowFromSeconds, so no page needs a particular set of buckets.
const (
	slowFromSeconds = 1.0
	slowUpToSeconds = 2.5
)

// appDurations are the request duration histograms applications
// commonly publish, in seconds.
var appDurations = []string{"http_request_duration_seconds",
	"http_server_requests_seconds",
	"http_server_request_duration_seconds"}

// latencyCounts are the requests timed since the process started and
// how many of them finished within bound seconds.
type latencyCounts struct{ total, within, bound float64 }

func (c latencyCounts) add(o latencyCounts) latencyCounts {
	if c.total == 0 {
		return o
	}
	if o.total > 0 && o.bound == c.bound {
		c.total += o.total
		c.within += o.within
	}
	return c
}

// since is what was counted after an earlier reading; false when the
// process restarted between them or its buckets changed.
func (c latencyCounts) since(e latencyCounts) (latencyCounts, bool) {
	d := latencyCounts{c.total - e.total, c.within - e.within, c.bound}
	ok := c.bound == e.bound && d.total >= 0 && d.within >= 0 &&
		d.within <= d.total
	return d, ok
}

func (c latencyCounts) slow() float64 { return c.total - c.within }

// histogramCounts reads histogram name into counts per key; a sample
// whose key is "" is left out. unit converts a bound into seconds.
func histogramCounts(
	body []byte, name string, unit float64,
	key func(map[string]string) string,
) map[string]latencyCounts {
	bound, ok := slowBound(body, name, unit)
	if !ok {
		return nil
	}
	out := map[string]latencyCounts{}
	forEachMetric(body, name+"_bucket",
		func(l map[string]string, v float64) {
			k := key(l)
			if k == "" || longLived(l) {
				return
			}
			c := out[k]
			c.bound = bound
			switch le := leSeconds(l["le"], unit); {
			case math.IsInf(le, 1):
				c.total += v
			case le == bound:
				c.within += v
			}
			out[k] = c
		})
	return out
}

// slowBound is the smallest bucket bound, in seconds, that a slow
// request is over; false when the histogram has none close enough.
func slowBound(body []byte, name string, unit float64) (float64, bool) {
	best := math.Inf(1)
	forEachMetric(body, name+"_bucket",
		func(l map[string]string, _ float64) {
			if le := leSeconds(l["le"], unit); le >= slowFromSeconds {
				best = min(best, le)
			}
		})
	return best, best <= slowUpToSeconds
}

func leSeconds(text string, unit float64) float64 {
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0
	}
	return v * unit
}

// longLivedWords in a route or protocol label mark requests that are
// meant to stay open: their duration says nothing.
var longLivedWords = []string{"websocket", "stream", "watch", "subscribe",
	"poll", "sse"}

// longLived reports a sample of requests that stay open on purpose.
// Leaving one out can only keep kwatch silent.
func longLived(labels map[string]string) bool {
	if labels["status"] == "101" || labels["code"] == "101" {
		return true
	}
	for _, label := range []string{"protocol", "path", "uri", "route",
		"handler"} {
		value := strings.ToLower(labels[label])
		for _, word := range longLivedWords {
			if strings.Contains(value, word) {
				return true
			}
		}
	}
	return false
}

// gatewayLatency reads a gateway's durations per backend key.
func gatewayLatency(
	p gatewayProduct, body []byte,
) map[string]latencyCounts {
	out := map[string]latencyCounts{}
	for _, name := range p.durations {
		for k, c := range histogramCounts(body, name, p.unit, p.key) {
			out[k] = out[k].add(c)
		}
	}
	return out
}

// appLatency reads an application's durations; false when its page has
// no histogram kwatch knows.
func appLatency(body []byte) (latencyCounts, bool) {
	for _, name := range appDurations {
		all := histogramCounts(body, name, 1,
			func(map[string]string) string { return "all" })
		if c, ok := all["all"]; ok {
			return c, true
		}
	}
	return latencyCounts{}, false
}
