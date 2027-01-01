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
	registry := metrics.DefaultRegistry()
	defer registry.Delivery.StandbysSynced.Store(0)
	defer registry.Delivery.ReplicasExpected.Store(0)
	ticker := time.NewTicker(replicaReportEvery)
	defer ticker.Stop()
	since := r.now()
	for {
		since = r.reportOnce(ctx, deps, source, since)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// reportOnce publishes the standbys once; since is when one last had
// the whole state or none was expected, and it returns the new since.
func (r *replicas) reportOnce(
	ctx context.Context, deps *serverDeps, source *storage.Source,
	since time.Time,
) time.Time {
	registry := metrics.DefaultRegistry()
	r.peers.seeFollowers(len(source.Followers()))
	synced, expected := syncedStandbys(source), r.peers.expected(ctx)
	registry.Delivery.StandbysSynced.Store(int64(synced))
	registry.Delivery.ReplicasExpected.Store(int64(expected))
	// Without standbys to run, nothing is missing.
	if synced > 0 || expected == 0 {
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
	return since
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
