package app

import (
	"context"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/alertmanager"
	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/pipeline"
)

const (
	alertmanagerComponent = "alertmanager-receiver"
	// alertmanagerRetry is how long the receiver waits before it tries
	// its port again.
	alertmanagerRetry = 30 * time.Second
)

// initAlerts builds the receiver's tracker when the receiver is on and
// the edition runs it. Without either it stays nil: no listener starts
// and /api/status reports it off.
func (p *pipelineBuild) initAlerts() {
	cfg := p.deps.runtime.Lifecycle().Alertmanager()
	if cfg.Enabled && p.deps.has(feature.AlertmanagerReceiver) {
		p.alerts = alertmanager.NewTracker(p.clock.Now)
	}
}

// alertmanagerRunner serves the receiver until ctx ends. It is an
// input of the pipeline: when the generation ends, for example when the
// Pro license does, the listener stops with it. Incidents keep the alert
// evidence they hold. A port that cannot be opened is logged and tried
// again; it never stops kwatch.
func (p *pipelineBuild) alertmanagerRunner(
	engine *pipeline.Engine,
) func(context.Context) {
	if p.alerts == nil {
		return nil
	}
	cfg := p.deps.runtime.Lifecycle().Alertmanager()
	return func(ctx context.Context) {
		p.alerts.SetEnabled(true)
		defer p.alerts.SetEnabled(false)
		record := p.auditLog.RecordAlert
		sink := engine.AlertSink(record, p.alerts.AddActivity)
		proc := alertmanager.NewProcessor(
			alertmanager.Options{Labels: cfg.Labels,
				Namespaces: cfg.Namespaces},
			alertmanager.NewResolver(p.model), sink, p.alerts, record,
			p.clock.Now)
		handler := alertmanager.NewHandler(cfg.Token,
			cfg.RateLimit.PerMinute, proc, p.clock.Now, nil)
		p.deps.replicas.serveAlerts(handler)
		defer p.deps.replicas.serveAlerts(nil)
		srv := alertmanager.NewServer(cfg.Port, handler,
			cfg.TLS.CertFile, cfg.TLS.KeyFile)
		for ctx.Err() == nil {
			err := srv.Serve(ctx)
			if err == nil || ctx.Err() != nil {
				return
			}
			klog.ErrorS(err, "alertmanager receiver could not serve; "+
				"trying again", "component", alertmanagerComponent,
				"port", cfg.Port)
			select {
			case <-ctx.Done():
			case <-time.After(alertmanagerRetry):
			}
		}
	}
}
