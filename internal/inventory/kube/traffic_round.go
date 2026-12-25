package kube

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/safego"
)

const (
	trafficEvery = time.Minute
	// maxGatewayPods bounds the pages read in one round.
	maxGatewayPods = 6
)

// PageSource reads a metrics page; *PageReader is the real one.
type PageSource interface {
	Read(
		ctx context.Context, scheme, ip, port, path string,
	) ([]byte, bool)
}

// TrafficRoundConfig configures the gateway metrics round.
type TrafficRoundConfig struct {
	Model  inventory.Reader
	Pages  PageSource
	Now    func() time.Time
	Submit Submit
	// Paused, when set, holds the round while the cluster is under
	// pressure.
	Paused func() bool
}

// TrafficRound reads the metrics of the ingress and gateway pods, and of
// scraped applications, once a minute. It records request durations
// (latency_round.go) and, on each Service whose requests failed, what they
// counted. A cluster without such pods, or pages that cannot be read,
// gives nothing. History is in memory.
type TrafficRound struct {
	cfg TrafficRoundConfig
	// previous holds the last reading of each pod and backend.
	previous map[string]trafficCounts
	read     map[string]bool
	episodes map[inventory.EntityID]*episode
	latency  *latencyRound
	// watched is the first round that could compare two readings.
	watched, last time.Time
}

// NewTrafficRound builds the round.
func NewTrafficRound(cfg TrafficRoundConfig) *TrafficRound {
	return &TrafficRound{cfg: cfg,
		previous: map[string]trafficCounts{}, read: map[string]bool{},
		episodes: map[inventory.EntityID]*episode{},
		latency:  newLatencyRound()}
}

// Run reads every trafficEvery until ctx ends.
func (r *TrafficRound) Run(ctx context.Context) {
	ticker := time.NewTicker(trafficEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			safego.Do("gateway-metrics", func() { r.Round(ctx) })
		}
	}
}

// serviceWindow is what one round counted for a Service.
type serviceWindow struct {
	counts trafficCounts
	pods   []string
}

// Round reads every gateway pod once.
func (r *TrafficRound) Round(ctx context.Context) {
	if r.cfg.Paused != nil && r.cfg.Paused() {
		return
	}
	names := newBackendNames(r.cfg.Model)
	windows := map[inventory.EntityID]*serviceWindow{}
	seen := map[string]trafficCounts{}
	read := map[string]bool{}
	r.latency.begin()
	proxies := map[inventory.EntityID]bool{}
	for _, gateway := range r.gateways() {
		proxies[gateway.id] = true
		r.readGateway(ctx, gateway, names, windows, seen, read)
	}
	r.previous, r.read = seen, read
	if len(read) > 0 {
		r.publish(ctx, windows)
	}
	r.latency.fromApps(ctx, r.cfg.Model, r.cfg.Pages, proxies)
	if out := r.latency.publish(r.cfg.Model, r.cfg.Now()); len(out) > 0 {
		r.cfg.Submit(ctx, out...)
	}
}

// gatewayPod is a gateway pod and the product it runs.
type gatewayPod struct {
	id      inventory.EntityID
	product gatewayProduct
}

// gateways lists the Running gateway pods, sorted and bounded.
func (r *TrafficRound) gateways() []gatewayPod {
	images := map[string][]string{}
	for _, c := range r.cfg.Model.Entities(KindContainer) {
		pod, _, _ := strings.Cut(c.Name, "/")
		image, _ := r.cfg.Model.Attribute(c, AttrImage)
		key := c.Namespace + "/" + pod
		images[key] = append(images[key], image.Value.AsText())
	}
	var out []gatewayPod
	for key, of := range images {
		ns, name, _ := strings.Cut(key, "/")
		if p, ok := gatewayProductOf(of); ok {
			out = append(out, gatewayPod{
				id: inventory.CoreID(KindPod, ns, name), product: p})
		}
	}
	sort.Slice(out, func(a, b int) bool {
		return out[a].id.Namespace+out[a].id.Name <
			out[b].id.Namespace+out[b].id.Name
	})
	return out[:min(len(out), maxGatewayPods)]
}

func gatewayProductOf(images []string) (gatewayProduct, bool) {
	for _, p := range gatewayProducts {
		if p.alone && len(images) != 1 ||
			p.with != "" && !strings.Contains(
				strings.Join(images, " "), p.with) {
			continue
		}
		for _, image := range images {
			for _, part := range p.images {
				if strings.Contains("/"+image, part) {
					return p, true
				}
			}
		}
	}
	return gatewayProduct{}, false
}

func (r *TrafficRound) readGateway(
	ctx context.Context, g gatewayPod, names backendNames,
	windows map[inventory.EntityID]*serviceWindow,
	seen map[string]trafficCounts, read map[string]bool,
) {
	body, ok := readPodPage(ctx, r.cfg.Model, r.cfg.Pages, g.id,
		g.product.port, g.product.path)
	if !ok {
		return
	}
	pod := g.id.Namespace + "/" + g.id.Name
	read[pod] = true
	r.latency.fromGateway(g.product, pod, body, names)
	for key, counts := range pageCounts(g.product, body) {
		seen[pod+" "+key] = *counts
		service, known := names.service(key)
		// A backend first listed since the last reading of this pod
		// counted from zero.
		delta, ok := counts.since(r.previous[pod+" "+key])
		if !known || !r.read[pod] || !ok {
			continue
		}
		w := windows[service]
		if w == nil {
			w = &serviceWindow{}
			windows[service] = w
		}
		w.counts.add(delta)
		if delta.failed() > 0 {
			w.pods = append(w.pods, pod)
		}
	}
}

// publish moves every Service's episode on and submits what changed.
func (r *TrafficRound) publish(
	ctx context.Context,
	windows map[inventory.EntityID]*serviceWindow,
) {
	now := r.cfg.Now()
	from := r.last
	r.last = now
	if from.IsZero() {
		return
	}
	if r.watched.IsZero() {
		r.watched = from
	}
	for id := range windows {
		if r.episodes[id] == nil {
			r.episodes[id] = &episode{}
		}
	}
	var out []inventory.Observation
	for id, e := range r.episodes {
		if !r.cfg.Model.Exists(id) {
			delete(r.episodes, id)
			continue
		}
		w := windows[id]
		if w == nil {
			w = &serviceWindow{}
		}
		if e.observe(w.counts, w.pods, r.watched, from, now) {
			out = append(out, e.observation(id, now))
		}
	}
	sort.Slice(out, func(a, b int) bool {
		return out[a].Entity.Namespace+out[a].Entity.Name <
			out[b].Entity.Namespace+out[b].Entity.Name
	})
	if len(out) > 0 {
		r.cfg.Submit(ctx, out...)
	}
}
