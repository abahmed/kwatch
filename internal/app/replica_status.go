package app

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/metrics"
	"github.com/abahmed/kwatch/internal/storage"
)

const (
	standbyComponent = "standby"
	// reasonStandbyMissing: no standby has everything, so a dead primary
	// would lose what it wrote last.
	reasonStandbyMissing = "standby_missing"
	replicaReportEvery   = 5 * time.Second
	// standbyMissingAfter leaves time for a restart or an upgrade.
	standbyMissingAfter = time.Minute
)

// report keeps the metrics and the health of the standbys current while
// this replica leads.
func (r *replicas) report(
	ctx context.Context, deps *serverDeps, source *storage.Source,
) {
	gauge := &metrics.DefaultRegistry().Delivery.StandbysSynced
	defer gauge.Store(0)
	ticker := time.NewTicker(replicaReportEvery)
	defer ticker.Stop()
	since := r.now()
	for {
		synced := syncedStandbys(source)
		gauge.Store(int64(synced))
		if synced > 0 {
			since = r.now()
		}
		if deps.healthServer != nil {
			state, reason := "running", ""
			if r.now().Sub(since) > standbyMissingAfter {
				state, reason = "degraded", reasonStandbyMissing
			}
			deps.healthServer.SetComponentStatus(standbyComponent,
				state, reason, reason == "")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func syncedStandbys(source *storage.Source) int {
	n := 0
	for _, state := range source.Followers() {
		if state.Synced {
			n++
		}
	}
	return n
}
