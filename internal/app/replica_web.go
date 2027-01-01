package app

import (
	"context"
	"net/http"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/alertmanager"
	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/replica"
	"github.com/abahmed/kwatch/internal/safego"
)

// What a standby passes on. Every pod is behind the Services, so each has
// to answer.
const (
	webDashboard    = "dashboard"
	webAlertmanager = "alertmanager"
)

// web answers what standbys pass on to this primary.
func (r *replicas) web(deps *serverDeps) replica.Session {
	var dashboard http.Handler
	if deps.dashboardServer != nil {
		dashboard = deps.dashboardServer.Handler()
	}
	return replica.WebSession(func(service string) http.Handler {
		switch service {
		case webDashboard:
			if deps.dashboardOff.Load() {
				return nil
			}
			return dashboard
		case webAlertmanager:
			if h := r.alerts.Load(); h != nil {
				return *h
			}
		}
		return nil
	})
}

// forwardDashboard makes a standby's dashboard answer with the primary's.
func (r *replicas) forwardDashboard(deps *serverDeps) {
	if r == nil {
		return
	}
	if deps.dashboardServer == nil {
		r.bareDashboard = true
		return
	}
	deps.dashboardServer.SetStandbys(r.standbys)
	next := replica.Forward(r.id, r.primary, webDashboard)
	deps.dashboardServer.SetForward(func() http.Handler {
		if r.primary() == "" {
			return nil
		}
		return next
	})
}

// standbys says where the standbys stand while this replica leads.
func (r *replicas) standbys() dashboard.Standbys {
	ctx, cancel := context.WithTimeout(context.Background(),
		peerReadTimeout)
	defer cancel()
	out := dashboard.Standbys{Primary: r.watch.identity,
		Configured: r.peers.expected(ctx)}
	if source := r.source.Load(); source != nil {
		out.Synced = syncedStandbys(source)
	}
	r.placeStandbys(&out)
	return out
}

// forwardPorts passes on what reaches this standby's own ports until ctx
// ends. They are free again when r.forwarding is done, before it leads.
func (r *replicas) forwardPorts(ctx context.Context) {
	lifecycle := r.runtime.Lifecycle()
	if cfg := lifecycle.Alertmanager(); cfg.Enabled {
		r.forwardPort(ctx, webAlertmanager, cfg.Port,
			cfg.TLS.CertFile, cfg.TLS.KeyFile)
	}
	// The license is checked by the replica that leads, so a standby may
	// run no dashboard of its own.
	if cfg := lifecycle.Dashboard(); cfg.Enabled && r.bareDashboard {
		r.forwardPort(ctx, webDashboard, cfg.Port,
			cfg.TLSCertFile, cfg.TLSKeyFile)
	}
}

func (r *replicas) forwardPort(
	ctx context.Context, service string, port int, cert, key string,
) {
	server := alertmanager.NewServer(port,
		replica.Forward(r.id, r.primary, service), cert, key)
	r.forwarding.Add(1)
	safego.Go("replica-"+service, func() {
		defer r.forwarding.Done()
		if err := server.Serve(ctx); err != nil && ctx.Err() == nil {
			klog.ErrorS(err, "this standby does not pass requests on",
				"component", "replica", "service", service)
		}
	})
}

// serveAlerts sets what answers Alertmanager while this replica leads; nil
// ends it.
func (r *replicas) serveAlerts(h http.Handler) {
	if r == nil {
		return
	}
	if h == nil {
		r.alerts.Store(nil)
		return
	}
	r.alerts.Store(&h)
}
