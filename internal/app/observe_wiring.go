package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	backends "github.com/abahmed/kwatch/internal/observe"
)

// observeRefreshTimeout bounds one round of backend detection.
const observeRefreshTimeout = 6 * time.Second

// observeEnabled reports whether kwatch reads the cluster's metrics and
// log backends: Pro, with investigation on, unless
// observability.disabled turns it off.
func observeEnabled(deps *serverDeps) bool {
	return deps.has(feature.Investigation) &&
		deps.has(feature.Observability) &&
		!deps.runtime.Lifecycle().Observability().Disabled
}

// observer returns the backend detector, built once; nil when the
// feature is off.
func (p *pipelineBuild) observer() *backends.Detector {
	if p.observe != nil || !observeEnabled(p.deps) {
		return p.observe
	}
	cfg := p.deps.runtime.Lifecycle().Observability()
	p.observe = backends.NewDetector(observeConfig(cfg),
		func() []backends.Service { return observeServices(p.model) },
		p.clock.Now).WithAddressGuard(kube.SensitiveProbeAddress)
	return p.observe
}

// observeConfig converts the settings to the detector's.
func observeConfig(cfg config.Observability) backends.Config {
	return backends.Config{
		Metrics: endpointOf(cfg.Metrics),
		Logs:    endpointOf(cfg.Logs.Backend()),
		Labels: backends.LabelScheme{Namespace: cfg.Logs.Labels.Namespace,
			Pod: cfg.Logs.Labels.Pod, Container: cfg.Logs.Labels.Container},
	}
}

func endpointOf(b config.ObservabilityBackend) backends.Endpoint {
	return backends.Endpoint{URL: b.URL, Prefix: b.PathPrefix,
		Tenant: b.Tenant, TokenFile: b.TokenFile}
}

// observeServices lists the Services of the model with their ports.
func observeServices(model inventory.Reader) []backends.Service {
	var out []backends.Service
	for _, id := range model.Entities(kube.KindService) {
		e, ok := model.Entity(id)
		if !ok {
			continue
		}
		attr, _ := e.Attribute(kube.AttrPorts)
		selector, _ := e.Attribute(kube.AttrSelector)
		out = append(out, backends.Service{Namespace: id.Namespace,
			Name: id.Name, Ports: servicePortNumbers(attr.Value.AsText()),
			Selector: selector.Value.AsText()})
	}
	return out
}

// servicePortNumbers reads the Service ports of "80/TCP->8080,443/...".
func servicePortNumbers(text string) []int {
	var ports []int
	for _, part := range strings.Split(text, ",") {
		num, _, _ := strings.Cut(part, "/")
		if n, err := strconv.Atoi(strings.TrimSpace(num)); err == nil {
			ports = append(ports, n)
		}
	}
	return ports
}

// refreshObserve runs the detector's round, when it is due, and is the
// check that keeps the backends' coverage state current.
func (p *pipelineBuild) refreshObserve() {
	d := p.observer()
	if d == nil {
		p.noteObserveOff()
		return
	}
	ctx, cancel := context.WithTimeout(
		context.Background(), observeRefreshTimeout)
	defer cancel()
	d.Refresh(ctx)
	p.noteObserve(d.Summary())
}

// observeOff is why kwatch reads no backends, or "" when it does.
func (p *pipelineBuild) observeOff() string {
	switch {
	case !p.deps.has(feature.Observability):
		return "not Pro"
	case !p.deps.has(feature.Investigation):
		return "investigation is off"
	case p.deps.runtime.Lifecycle().Observability().Disabled:
		return "disabled"
	}
	return ""
}

// observeStatus is the /status line of the backends.
func (p *pipelineBuild) observeStatus() string {
	if why := p.observeOff(); why != "" {
		return "off (" + why + ")"
	}
	if p.observe == nil {
		return ""
	}
	return p.observe.Summary()
}

// noteObserve logs the backends when they differ from the last line
// logged, so a steady refresh says nothing.
func (p *pipelineBuild) noteObserve(summary string) {
	if summary == "" || summary == p.observeNoted {
		return
	}
	p.observeNoted = summary
	klog.Infof("observability: %s", summary)
}

// noteObserveOff logs once that no backends are read, and why.
func (p *pipelineBuild) noteObserveOff() {
	if why := p.observeOff(); why != "" && p.observeNoted == "" {
		p.observeNoted = "off"
		klog.Infof("observability: off (%s)", why)
	}
}

// observeTools are the backends found, as coverage tools.
func (p *pipelineBuild) observeTools() []health.CoverageTool {
	if p.observe == nil {
		return nil
	}
	var out []health.CoverageTool
	for _, t := range p.observe.Tools() {
		out = append(out, health.CoverageTool{Name: t.Name, State: t.State})
	}
	return out
}
