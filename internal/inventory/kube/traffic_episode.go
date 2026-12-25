package kube

import (
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// What gateways counted for a Service, on the Service. The counts are
// those of the current episode: from the first failed request until
// trafficHold passed without one.
const (
	AttrGatewayRequests = "gateway.requests"
	AttrGatewayErrors   = "gateway.errors"
	AttrGatewayNotFound = "gateway.notfound"
	AttrGatewayTimeouts = "gateway.timeouts"
	// AttrGatewayLatency is the mean seconds a request took.
	AttrGatewayLatency = "gateway.latency.seconds"
	// AttrGatewayFailingSince is set when requests began to fail after
	// trafficQuietBefore without a failed one, and kept failing.
	AttrGatewayFailingSince = "gateway.failing.since"
	// AttrGatewayPods are the gateway pods that counted the failures,
	// "namespace/name" comma separated.
	AttrGatewayPods = "gateway.pods"
)

const (
	trafficSource      = "gateway-metrics"
	trafficHold        = 5 * time.Minute
	trafficQuietBefore = 15 * time.Minute
)

// episode is the history of one Service's failures.
type episode struct {
	total    trafficCounts
	lastFail time.Time
	// quiet is when the previous episode's last request failed.
	quiet         time.Time
	began, since  time.Time
	failingRounds int
	pods          map[string]bool
}

// observe adds one round's counts. watched is since when the gateways
// have been read; from is the previous round. It reports whether the
// Service has anything to tell.
func (e *episode) observe(
	c trafficCounts, pods []string, watched, from, now time.Time,
) (tell bool) {
	if !e.lastFail.IsZero() && now.Sub(e.lastFail) > trafficHold &&
		c.failed() == 0 {
		*e = episode{quiet: e.lastFail}
		return true
	}
	if c.failed() > 0 {
		e.fail(pods, watched, from, now)
	}
	if e.lastFail.IsZero() {
		return false
	}
	e.total.add(c)
	return c.requests > 0
}

func (e *episode) fail(
	pods []string, watched, from, now time.Time,
) {
	if e.lastFail.IsZero() {
		quietFrom := watched
		if e.quiet.After(quietFrom) {
			quietFrom = e.quiet
		}
		e.pods = map[string]bool{}
		if from.Sub(quietFrom) >= trafficQuietBefore {
			e.began = from
		}
	}
	e.lastFail = now
	e.failingRounds++
	if e.failingRounds >= 2 {
		e.since = e.began
	}
	for _, p := range pods {
		e.pods[p] = true
	}
}

// observation describes the episode of a Service; an ended one is all
// zero.
func (e *episode) observation(
	service inventory.EntityID, now time.Time,
) inventory.Observation {
	t := e.total
	attrs := map[string]inventory.Value{
		AttrGatewayRequests: inventory.Number(t.requests),
		AttrGatewayErrors:   inventory.Number(t.errors),
		AttrGatewayNotFound: inventory.Number(t.notFound),
		AttrGatewayTimeouts: inventory.Number(t.timeouts),
	}
	if t.timed > 0 {
		attrs[AttrGatewayLatency] = inventory.Number(t.seconds / t.timed)
	}
	if !e.lastFail.IsZero() {
		pods := make([]string, 0, len(e.pods))
		for p := range e.pods {
			pods = append(pods, p)
		}
		sort.Strings(pods)
		attrs[AttrGatewayPods] = inventory.Text(strings.Join(pods, ","))
		if !e.since.IsZero() {
			attrs[AttrGatewayFailingSince] = inventory.Time(e.since)
		}
	}
	return inventory.Observation{Kind: inventory.Observed,
		Source: trafficSource, At: now, Entity: service,
		Attributes: attrs}
}
