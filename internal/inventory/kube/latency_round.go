package kube

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The request durations are read in the gateway round: from the gateway
// pages it already holds, and from the pages of applications that ask to
// be scraped (prometheus.io/scrape), for Services no gateway times.
const (
	maxLatencyAppPods     = 20
	maxAppPodsPerService  = 2
	latencyFromGateway    = "gateway"
	latencyFromAppMetrics = "application"
)

// latencyRound keeps the last readings and each Service's history.
type latencyRound struct {
	previous, seen map[string]latencyCounts
	read, pages    map[string]bool
	gateway, app   map[inventory.EntityID]latencyCounts
	history        map[inventory.EntityID]*slowness
	last           time.Time
}

func newLatencyRound() *latencyRound {
	return &latencyRound{previous: map[string]latencyCounts{},
		read:    map[string]bool{},
		history: map[inventory.EntityID]*slowness{}}
}

func (l *latencyRound) begin() {
	l.seen, l.pages = map[string]latencyCounts{}, map[string]bool{}
	l.gateway = map[inventory.EntityID]latencyCounts{}
	l.app = map[inventory.EntityID]latencyCounts{}
}

// delta keeps a reading and returns what was counted since the last one
// of the same page; a series first seen on a page read before counted
// from zero.
func (l *latencyRound) delta(
	pod, key string, c latencyCounts,
) (latencyCounts, bool) {
	l.pages[pod] = true
	l.seen[pod+" "+key] = c
	if !l.read[pod] {
		return latencyCounts{}, false
	}
	before, ok := l.previous[pod+" "+key]
	if !ok {
		before = latencyCounts{bound: c.bound}
	}
	return c.since(before)
}

func (l *latencyRound) fromGateway(
	p gatewayProduct, pod string, body []byte, names backendNames,
) {
	l.pages[pod] = true
	for key, c := range gatewayLatency(p, body) {
		d, ok := l.delta(pod, key, c)
		if service, known := names.service(key); ok && known {
			l.gateway[service] = l.gateway[service].add(d)
		}
	}
}

// appTargets are the pods whose pages are read for their durations:
// ready pods that ask to be scraped, behind a Service no gateway timed.
func (l *latencyRound) appTargets(
	model inventory.Reader, gateways map[inventory.EntityID]bool,
) map[inventory.EntityID][]inventory.EntityID {
	services := model.Entities(KindService)
	slices.SortFunc(services, func(a, b inventory.EntityID) int {
		return strings.Compare(a.String(), b.String())
	})
	out := map[inventory.EntityID][]inventory.EntityID{}
	total := 0
	for _, service := range services {
		if l.gateway[service].total >= minTimedRequests {
			continue
		}
		for _, pod := range SelectedPodsOf(model, service) {
			if total >= maxLatencyAppPods ||
				len(out[service]) >= maxAppPodsPerService {
				break
			}
			if scraped(model, pod) && !gateways[pod] {
				out[service] = append(out[service], pod)
				total++
			}
		}
	}
	return out
}

func scraped(model inventory.Reader, pod inventory.EntityID) bool {
	scrape, _ := model.Attribute(pod, AttrScrape)
	_, _, _, ok := ScrapeTarget(scrape.Value.AsText())
	return ok && podServes(model, pod)
}

func (l *latencyRound) fromApps(
	ctx context.Context, model inventory.Reader, pages PageSource,
	gateways map[inventory.EntityID]bool,
) {
	read := map[inventory.EntityID]latencyCounts{}
	fetched := map[inventory.EntityID]bool{}
	for service, pods := range l.appTargets(model, gateways) {
		for _, pod := range pods {
			if !fetched[pod] {
				fetched[pod] = true
				read[pod] = l.readApp(ctx, model, pages, pod)
			}
			l.app[service] = l.app[service].add(read[pod])
		}
	}
}

func (l *latencyRound) readApp(
	ctx context.Context, model inventory.Reader, pages PageSource,
	pod inventory.EntityID,
) latencyCounts {
	scrape, _ := model.Attribute(pod, AttrScrape)
	scheme, port, path, _ := ScrapeTarget(scrape.Value.AsText())
	ip, _ := model.Attribute(pod, AttrPodIP)
	body, ok := pages.Read(ctx, scheme, ip.Value.AsText(), port, path)
	if !ok {
		return latencyCounts{}
	}
	c, ok := appLatency(body)
	if !ok {
		return latencyCounts{}
	}
	d, ok := l.delta("app "+pod.Namespace+"/"+pod.Name, "all", c)
	if !ok {
		return latencyCounts{}
	}
	return d
}

// publish moves every Service's history on and returns what changed.
func (l *latencyRound) publish(
	model inventory.Reader, now time.Time,
) []inventory.Observation {
	l.previous, l.read = l.seen, l.pages
	from := l.last
	l.last = now
	if from.IsZero() {
		return nil
	}
	l.startHistories()
	var out []inventory.Observation
	for id, s := range l.history {
		if !model.Exists(id) {
			delete(l.history, id)
			continue
		}
		c, source := l.gateway[id], latencyFromGateway
		if c.total < minTimedRequests && l.app[id].total > 0 {
			c, source = l.app[id], latencyFromAppMetrics
		}
		facts := func() string { return standingFacts(model, id) }
		if s.observe(c, facts, from, now) {
			out = append(out, s.observation(id, source, now))
		}
	}
	slices.SortFunc(out, func(a, b inventory.Observation) int {
		return strings.Compare(a.Entity.String(), b.Entity.String())
	})
	return out
}

// startHistories begins the history of every Service timed for the
// first time.
func (l *latencyRound) startHistories() {
	for _, windows := range []map[inventory.EntityID]latencyCounts{
		l.gateway, l.app} {
		for id, c := range windows {
			if l.history[id] == nil && c.total >= minTimedRequests {
				l.history[id] = &slowness{}
			}
		}
	}
}
