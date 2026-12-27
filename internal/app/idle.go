package app

import (
	"context"
	"errors"

	"github.com/abahmed/kwatch/internal/storage"
)

// noSession is the session record of a leader that does not monitor. The
// last monitoring session stays the last one in the state file, so the
// next start that monitors reports the time in between as unwatched.
type noSession struct{}

func (noSession) EndSession(context.Context, string) {}

// runIdle is the leader session of a kwatch whose license does not let it
// watch the cluster. The pod is up and answers /health, which says why;
// it is never ready. It delivers its messages, follows the license and
// the configuration, serves no dashboard and reads nothing of the cluster.
// The session ends for a new one as soon as the license allows monitoring.
func runIdle(
	ctx, activeCtx context.Context, cancel context.CancelFunc,
	deps *serverDeps, lic *licenseSession, state *storage.Store,
) error {
	closeDashboard(deps)
	attachOutbox(deps, state)
	disk := diskState{store: state, client: deps.clients.Kubernetes}
	threads := restoreThreads(deps, disk)
	defer deps.threadWake.detach()
	supervisor, guard := newComponentSupervisor(deps.clients.Clock.Now),
		&storeGuard{}
	supervisor.startOwned(activeCtx, deliveryComponent(deps))
	if deps.runtime.Lifecycle().CRDEnabled() {
		supervisor.startOptional(activeCtx,
			monitoredComponent(deps, "crd-watcher", runCRDWatcher))
	}
	deps.sessionLive.Store(true)
	lic.watch(activeCtx)
	err := awaitSessionEnd(ctx, supervisor, lic)
	cancel()
	lic.stop()
	finishActiveSession(ctx, activeShutdown{
		supervisor: supervisor, delivery: deps.deliveryManager,
		threads: threads, session: noSession{}, state: state, guard: guard,
		handOver:       deps.replicas.handOver,
		failed:         err != nil && !errors.Is(err, errLicenseChanged),
		leadershipLost: leadershipLost(ctx, deps),
		lastRenewal:    lastRenewalFrom(deps),
		now:            deps.clients.Clock.Now,
	})
	return err
}
