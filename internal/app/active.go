package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/storage"
	"github.com/abahmed/kwatch/internal/upgrader"
)

// defaultDataDir holds the state file when KWATCH_DATA_DIR is unset. The
// deployment mounts the kwatch data volume here.
const defaultDataDir = "/var/lib/kwatch"

func dataDir() string {
	if dir := os.Getenv("KWATCH_DATA_DIR"); dir != "" {
		return dir
	}
	return defaultDataDir
}

// runActiveComponents is the leader session: it claims the state file,
// runs startup bookkeeping and supervises every active component until
// leadership or the application ends.
func runActiveComponents(ctx context.Context, deps *serverDeps) error {
	activeCtx, cancel := context.WithCancel(applicationContext(deps))
	defer cancel()
	go fenceOnLeadershipLoss(ctx, activeCtx, cancel)

	defer deps.replicas.endLead()
	state, err := openToLead(activeCtx, deps)
	if err != nil {
		return err
	}
	disk := diskState{store: state, client: deps.clients.Kubernetes}
	lic := startLicense(activeCtx, deps, disk)
	if lic.idle() {
		return runIdle(ctx, activeCtx, cancel, deps, lic, state)
	}
	session := newSessionStartup(deps, disk)
	result, err := session.Start(activeCtx)
	if err != nil {
		return failStartup(deps, cancel, lic, state, "startup", err)
	}
	detachSessions := stateReady(deps, disk)
	announceSession(deps, state, session, disk)
	lic.watch(activeCtx)

	threads := restoreThreads(deps, disk)
	defer deps.threadWake.detach()
	supervisor, guard := newComponentSupervisor(deps.clients.Clock.Now),
		&storeGuard{}
	startActiveComponents(activeCtx, deps, supervisor,
		activeResources{state: state, disk: disk, result: result,
			session: session, threads: threads, guard: guard, lic: lic})
	err = awaitLiveSession(ctx, deps, supervisor, lic)
	// Readiness goes first: the session is over from this moment, and the
	// shutdown work below can take many seconds.
	deps.readiness.withdraw()
	cancel()
	lic.stop()
	finishActiveSession(ctx, activeShutdown{detach: detachSessions,
		supervisor: supervisor, delivery: deps.deliveryManager,
		threads: threads, session: session, state: state, guard: guard,
		handOver:       deps.replicas.handOver,
		failed:         err != nil && !errors.Is(err, errLicenseChanged),
		leadershipLost: leadershipLost(ctx, deps),
		lastRenewal:    lastRenewalFrom(deps),
		now:            deps.clients.Clock.Now,
	})
	return err
}

// stateEditionLast is where 1.x records the edition its last start ran.
const stateEditionLast = "edition.last"

// recordEdition writes what 1.x wrote for a licensed start. An older
// kwatch started on this state then carries on without announcing a
// change of edition.
func recordEdition(disk diskState) {
	record := struct {
		Edition string `json:"edition"`
	}{Edition: "pro"}
	if err := disk.put(stateEditionLast, record); err != nil {
		klog.ErrorS(err, "record the edition for older versions",
			"component", "startup")
	}
}

// failStartup ends a session that could not finish its startup state work
// and reports the state component as failed.
func failStartup(
	deps *serverDeps, cancel context.CancelFunc, lic *licenseSession,
	state *storage.Store, stage string, err error,
) error {
	closeEarly(cancel, lic, state)
	deps.healthServer.SetComponentError("state", err)
	return startFailure(fmt.Errorf("state: %s: %w", stage, err))
}

func newSessionStartup(deps *serverDeps, disk diskState) *startupManager {
	session := newStartupManagerWithRuntime(
		disk, deps.runtime, deps.clients.Clock,
		newKubernetesRestartEvidence(
			deps.clients.Kubernetes, kubeclient.GetNamespace()),
	)
	session.gapReport = true
	session.configDigest = configDigest()
	return session
}

// awaitLiveSession ties liveness to pipeline progress while the session
// runs. It is armed after the components start: they stamp pipeline
// progress, which a standby wait would otherwise leave stale.
func awaitLiveSession(
	ctx context.Context, deps *serverDeps,
	supervisor *componentSupervisor, lic *licenseSession,
) error {
	defer armLiveness(deps)()
	return awaitSessionEnd(ctx, supervisor, lic)
}

// awaitSessionEnd blocks until a required component fails, leadership
// ends, or the license asks for a new generation.
func awaitSessionEnd(
	ctx context.Context, supervisor *componentSupervisor,
	lic *licenseSession,
) error {
	select {
	case err := <-supervisor.errCh:
		return err
	case <-ctx.Done():
		return nil
	case <-lic.restarted():
		return errLicenseChanged
	}
}

// announceSession tells the providers what this start found, once each:
// the startup message and the unsent jobs, and the refused KwatchConfig; then it keeps the spec that applied cleanly.
func announceSession(
	deps *serverDeps, state *storage.Store, session *startupManager,
	disk diskState,
) {
	announceStartup(deps, state, session)
	recordEdition(disk)
	announceOverlay(deps, disk)
	rememberOverlay(deps, disk)
}

// announceStartup queues the jobs the last session never sent, then the
// startup message, so old work goes out before any new incident.
func announceStartup(
	deps *serverDeps, state *storage.Store, session *startupManager,
) {
	attachOutbox(deps, state)
	if msg, ok := session.StartupMessage(); ok {
		deps.deliveryManager.Notify(msg)
	}
}

// restoreThreads restores saved provider threads and wakes the saver
// when new ones appear. The caller detaches it when the session ends.
func restoreThreads(deps *serverDeps, disk diskState) *threadSaver {
	threads := newThreadSaver(deps.deliveryManager, disk)
	threads.Restore()
	deps.threadWake.attach(threads)
	return threads
}

// leadershipLost reports whether the leader context ended on its own. On
// a normal shutdown the application context ends first and the Lease is
// still held, because kwatch releases it only after shutdown finishes.
func leadershipLost(leaderCtx context.Context, deps *serverDeps) bool {
	return leaderCtx.Err() != nil && applicationContext(deps).Err() == nil
}

// activeShutdown is what the leader session releases when it ends.
type activeShutdown struct {
	// detach, when set, takes the state file from the dashboard's
	// sessions first: sign-ins go on in memory.
	detach     func()
	supervisor *componentSupervisor
	delivery   deliveryStopper
	threads    *threadSaver
	session    sessionEnder
	state      *storage.Store
	// handOver waits, bounded, until a standby has the last writes.
	handOver func()
	guard    *storeGuard
	failed   bool
	// leadershipLost fences delivery: another replica may already lead,
	// so queued jobs are dead-lettered instead of sent.
	leadershipLost bool
	// lastRenewal and now cap the delivery drain at the remaining Lease
	// time; both nil keeps the fixed drain timeout.
	lastRenewal func() time.Time
	now         func() time.Time
}

// storeGuard records that a background writer outlived its component and
// may still reach the store. The zero value and nil mean no such writer.
type storeGuard struct{ abandoned atomic.Bool }

func (g *storeGuard) abandon() {
	if g != nil {
		g.abandoned.Store(true)
	}
}

func (g *storeGuard) busy() bool {
	return g != nil && g.abandoned.Load()
}

// sessionEnder records how the runtime session ended.
type sessionEnder interface {
	EndSession(ctx context.Context, reason string)
}

// finishActiveSession stops the leader session in order: components,
// delivery, the final thread save, the session end marker, then the state
// file. Delivery drains before the thread save so the thread IDs created
// by the last sends are saved too. Each
// step is bounded (see serve.go for the budget). The store is closed only
// when every writer has returned, including the pipeline's storage
// writer; otherwise it stays open until the process exits, because
// closing it under a running write is unsafe and the process is
// terminating anyway.
func finishActiveSession(parent context.Context, s activeShutdown) {
	if s.detach != nil {
		s.detach()
	}
	stopped := waitForSupervisor(s.supervisor)
	if !stopDelivery(
		parent, s.delivery, s.leadershipLost, s.leaseDrainBudget(),
	) {
		// The final outbox write is still running against the store.
		s.guard.abandon()
	}
	flushed := s.threads.Flush(parent)
	s.threads.Close()
	ended := endSession(parent, s.session, s.endReason(),
		sessionEndTimeout)
	if !stopped || !flushed || !ended || s.guard.busy() {
		recordShutdownTimeout("state-store")
		return
	}
	if s.handOver != nil {
		s.handOver()
	}
	closeStore(s.state)
}

// endReason is the stop record of the session: internal_failure when a
// required component failed, leader_handoff when the Lease was lost,
// else graceful_shutdown (a signal, as in a rollout). A crash writes
// none, which the next start reads as an unclean stop.
func (s activeShutdown) endReason() string {
	switch {
	case s.failed:
		return "internal_failure"
	case s.leadershipLost:
		return "leader_handoff"
	default:
		return "graceful_shutdown"
	}
}

// endSession writes the session end marker within timeout and reports
// whether the write returned in time.
func endSession(
	parent context.Context, session sessionEnder, reason string,
	timeout time.Duration,
) bool {
	ctx, cancel := context.WithTimeout(
		context.WithoutCancel(parent), timeout)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		session.EndSession(ctx, reason)
	}()
	select {
	case <-done:
		return true
	case <-ctx.Done():
		recordShutdownTimeout("session-end")
		return false
	}
}

// activeResources are what the leader session hands its components.
type activeResources struct {
	state   *storage.Store
	disk    diskState
	result  startupResult
	session *startupManager
	threads *threadSaver
	// guard records whether a component may still write to the store.
	guard *storeGuard
	lic   *licenseSession
}

func startActiveComponents(
	ctx context.Context,
	deps *serverDeps,
	supervisor *componentSupervisor,
	res activeResources,
) {
	// The pipeline's progress clock was stamped when the process booted. A
	// replica that waited as standby would otherwise look stalled the
	// moment it starts leading.
	deps.pipelineProgress.Touch(deps.clients.Clock.Now())
	supervisor.startOwned(ctx, deliveryComponent(deps))
	supervisor.startOwned(ctx, pipelineComponent(deps, res))
	upgraderConfig := deps.runtime.Lifecycle().Upgrader()
	optional := []componentSpec{
		monitoredRun(deps, "telemetry", configureTelemetryRunner(
			deps.runtime.Lifecycle().Telemetry(), res.disk,
			res.result.ClusterID, res.result.CurrentVersion,
			deps.clients.Clock.Now, deps.clients.PlatformHTTP,
		)),
		monitoredRun(deps, "upgrader", upgrader.NewUpgrader(
			&upgraderConfig, deps.deliveryManager, res.disk,
			deps.clients.PlatformHTTP,
		).CheckUpdates),
		selfReportedRun(deps, "rbac", deps.securityMonitor.Start),
		monitoredRun(deps, "alive", aliveRecorder(res.session)),
		monitoredRun(deps, "threads", runThreadSaver(res.threads)),
		monitoredRun(deps, "state-compactor",
			runCompactor(res.state, storeMetrics(deps),
				statePolicy(deps.runtime.Lifecycle().State()))),
		selfAlertRun(deps, res.disk),
	}
	optional = append(optional, conditionalComponents(deps)...)
	for _, component := range optional {
		supervisor.startOptional(ctx, component)
	}
	// From here a lost Lease is no longer a failed session start.
	deps.sessionLive.Store(true)
}

// deliveryComponent is delivery's supervised component.
func deliveryComponent(deps *serverDeps) componentSpec {
	return componentSpec{
		name:     "delivery",
		required: true,
		progress: deliveryProgress(deps),
		run: func(ctx context.Context) error {
			return runDelivery(ctx, deps)
		},
	}
}

// pipelineComponent is the pipeline's supervised component.
func pipelineComponent(
	deps *serverDeps, res activeResources,
) componentSpec {
	return componentSpec{
		name:     "pipeline",
		required: true,
		progress: deps.pipelineProgress,
		// Build, restore and the first full pass report nothing; allow
		// what liveness allows before the first report of this run.
		startupTimeout: pipelineLivenessStall,
		freshStart:     true,
		run: func(ctx context.Context) error {
			return runPipeline(ctx, deps, res.state, res.guard,
				res.session.gap())
		},
	}
}

// conditionalComponents are the optional components that only some
// configurations run.
func conditionalComponents(deps *serverDeps) []componentSpec {
	optional := []componentSpec{heartbeatComponent(deps)}
	if deps.runtime.Lifecycle().CRDEnabled() {
		optional = append(optional,
			monitoredComponent(deps, "crd-watcher", runCRDWatcher))
	}
	return optional
}
