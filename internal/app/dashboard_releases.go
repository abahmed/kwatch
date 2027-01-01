package app

import (
	"context"

	"github.com/abahmed/kwatch/internal/dashboard"
)

// dashboardReleases keeps the release book of the dashboard's Releases
// page with the pipeline, in the state file when there is one. kwatch's
// own workload (own_workload.go) is left out: its rollouts are kwatch
// restarting.
func (p *pipelineBuild) dashboardReleases() func(context.Context) {
	dash := p.deps.dashboardServer
	own := dashboard.OwnWorkload{Namespace: envOrKwatch("POD_NAMESPACE"),
		Name: p.deps.own.name}
	return func(ctx context.Context) {
		dash.RunReleases(ctx, p.state, own)
	}
}
