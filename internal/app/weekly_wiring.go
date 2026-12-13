package app

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification/compose"
)

// weeklyRunner is the runner of the weekly summary, or nil while it is
// off or the edition does not include it. It runs inside the pipeline,
// so only the leader sends.
func (p *pipelineBuild) weeklyRunner() func(context.Context) {
	cfg := p.deps.runtime.Lifecycle().WeeklySummary()
	if !cfg.Enabled || !p.deps.has(feature.WeeklySummary) {
		return nil
	}
	w := &weeklySummary{
		cfg: cfg, now: p.clock.Now,
		store:     diskWeeklyStore{disk: diskState{store: p.state}},
		ready:     p.allSynced.Load,
		incidents: p.weeklyIncidents,
		writer:    p.weeklyWriter,
		providers: p.deps.deliveryManager.ProviderNames,
		send:      p.deps.deliveryManager.NotifyIncident,
	}
	return func(ctx context.Context) {
		ticker := time.NewTicker(weeklyCheckInterval)
		defer ticker.Stop()
		w.run(ctx, ticker.C)
	}
}

// weeklyIncidents are the incidents of the latest published view.
func (p *pipelineBuild) weeklyIncidents() []incident.Incident {
	if v := p.incidents.View(); v != nil {
		return v.Incidents()
	}
	return nil
}

// weeklyWriter links the dashboard when it has an address.
func (p *pipelineBuild) weeklyWriter() compose.Writer {
	w := compose.NewWriter(p.deps.clusterName(), nil)
	if p.links != nil {
		w.Dashboard = p.links.address
	}
	return w
}
