package kube

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// What CoreDNS measures about its own answers and about the resolvers it
// forwards to.
const (
	// AttrDNSAnswerMillis is how long the slowest cluster DNS pod took to
	// answer, on average, since the previous round.
	AttrDNSAnswerMillis = "dns.answer.ms"
	// AttrDNSUpstreamSlow is the resolver that took longest to answer the
	// cluster DNS, AttrDNSUpstreamMillis how long, on average.
	AttrDNSUpstreamSlow   = "dns.upstream.slow"
	AttrDNSUpstreamMillis = "dns.upstream.ms"
	// AttrDNSUpstreamDown lists the resolvers that failed CoreDNS's
	// health check since the previous round.
	AttrDNSUpstreamDown = "dns.upstream.down"
)

// upstreamTimes are the histogram sum and count of one resolver.
type upstreamTimes struct{ sum, count float64 }

// dnsTimes records, from the DNS pods' pages by pod IP, how long answers
// take and which resolvers are slow or fail their health check. CoreDNS
// exports the numbers of a resolver only once it asked it something.
func (p *Prober) dnsTimes(
	pages map[string][]byte, attrs map[string]inventory.Value, now time.Time,
) {
	slowest := map[string]float64{}
	down := map[string]bool{}
	answer, measured := 0.0, false
	for ip, body := range pages {
		sum, _ := sumMetric(body, "coredns_dns_request_duration_seconds_sum")
		count, ok := sumMetric(body,
			"coredns_dns_request_duration_seconds_count")
		if mean, known := p.rates.meanRate("dns/answer/"+ip, now, sum,
			count); ok && known {
			answer, measured = max(answer, mean), true
		}
		p.upstreamsOf(ip, body, now, slowest, down)
	}
	if measured {
		attrs[AttrDNSAnswerMillis] = inventory.Number(answer * 1000)
	}
	if to := slowestOf(slowest); to != "" {
		attrs[AttrDNSUpstreamSlow] = inventory.Text(to)
		attrs[AttrDNSUpstreamMillis] = inventory.Number(slowest[to] * 1000)
	}
	if len(down) > 0 {
		attrs[AttrDNSUpstreamDown] = inventory.Text(strings.Join(
			slices.Sorted(maps.Keys(down)), ","))
	}
}

// upstreamsOf adds what one DNS pod's page says of its resolvers: the mean
// time each takes, and those that fail their health check.
func (p *Prober) upstreamsOf(
	ip string, body []byte, now time.Time,
	slowest map[string]float64, down map[string]bool,
) {
	for to, t := range dnsUpstreamTimes(body) {
		if mean, known := p.rates.meanRate("dns/up/"+ip+"/"+to, now,
			t.sum, t.count); known {
			slowest[to] = max(slowest[to], mean)
		}
	}
	for to, failures := range dnsUpstreamFailures(body) {
		if rate, known := p.rates.rate("dns/down/"+ip+"/"+to, now,
			failures); known && rate > 0 {
			down[to] = true
		}
	}
}

// dnsUpstreamTimes are the answer times of each resolver. CoreDNS renamed
// the metric from forward to proxy.
func dnsUpstreamTimes(body []byte) map[string]upstreamTimes {
	out := map[string]upstreamTimes{}
	for _, name := range []string{"coredns_proxy_request_duration_seconds",
		"coredns_forward_request_duration_seconds"} {
		forEachMetric(body, name+"_sum", func(
			labels map[string]string, value float64,
		) {
			t := out[labels["to"]]
			t.sum += value
			out[labels["to"]] = t
		})
		forEachMetric(body, name+"_count", func(
			labels map[string]string, value float64,
		) {
			t := out[labels["to"]]
			t.count += value
			out[labels["to"]] = t
		})
	}
	delete(out, "")
	return out
}

// dnsUpstreamFailures are the failed health checks of each resolver.
func dnsUpstreamFailures(body []byte) map[string]float64 {
	out := map[string]float64{}
	for _, name := range []string{
		"coredns_proxy_healthcheck_failures_total",
		"coredns_forward_healthcheck_failures_total"} {
		forEachMetric(body, name, func(
			labels map[string]string, value float64,
		) {
			out[labels["to"]] += value
		})
	}
	delete(out, "")
	return out
}

// slowestOf is the resolver with the longest mean, the first by name when
// two are equal.
func slowestOf(means map[string]float64) string {
	best := ""
	for to, mean := range means {
		if best == "" || mean > means[best] ||
			mean == means[best] && to < best {
			best = to
		}
	}
	return best
}
