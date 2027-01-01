package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/delivery"
	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/heartbeat"
	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/rbac"
	"github.com/abahmed/kwatch/internal/storage"
)

// serverDeps contains the components owned by the application runtime. The
// grouping makes ownership and shutdown ordering visible without hiding the
// composition wiring in a generic component registry.
type serverDeps struct {
	ctx             context.Context
	cancel          context.CancelFunc
	runtime         config.RuntimeConfig
	clients         kubeclient.ClientSet
	healthServer    *health.HealthServer
	dashboardServer *dashboard.Server
	// dashboardOff is true once this generation closed its dashboard
	// because the license does not let kwatch watch the cluster.
	dashboardOff     atomic.Bool
	readiness        *readinessCoordinator
	deliveryManager  *delivery.Manager
	securityMonitor  *rbac.Monitor
	heartbeat        *heartbeat.HeartbeatMonitor
	pipelineProgress *componentProgress
	threadWake       *threadWake
	// license is the licensing wiring; nil runs without licensing.
	license *licenseSetup
	// overlay is how the startup KwatchConfig turned out.
	overlay overlayOutcome
	// displayName is the cluster name shown to people; see
	// clusterName.
	displayName string
	// self is kwatch's view of itself while a pipeline runs, for the
	// dashboard overview (self_report.go).
	self selfHolder
	// licenseRestart is set when the leader session ended because the
	// license changed whether kwatch watches; RunWithClock then rebuilds.
	licenseRestart atomic.Bool
	// leaseLost is set when the election ended because this pod lost the
	// Lease while the application still ran: kwatch then rejoins the
	// election in a new generation instead of exiting.
	leaseLost atomic.Bool
	// sessionLive is set once the leader session started its components.
	sessionLive atomic.Bool
	// startFailed is set when the election ended in a rejoin before the
	// leader session started its components; the rejoin then backs off.
	startFailed atomic.Bool
	// stop closes when the process is asked to stop (notifyStop). stopped
	// is set when that, or the canceled application context, ended the
	// generation: it is then never rebuilt.
	stop    <-chan struct{}
	stopped atomic.Bool
	// rebuild paces the retries of a generation built after a license
	// change; nil on a first start, which never retries.
	rebuild *rebuildRetry
	// openedStore is the state file the leader session opened. A rebuild
	// waits for its Done before the next generation reopens the file.
	openedStore atomic.Pointer[storage.Store]
	// openState opens the state file; nil uses storage.Open.
	openState stateOpener

	// replicas keeps this pod's copy of the primary's state while it
	// waits, and serves its own while it leads; nil without standbys.
	replicas *replicas
	// own is kwatch's own workload, read from its pod (own_workload.go).
	own ownWorkload

	// releaseLease is set after a graceful active session so shutdown can
	// hand over the Lease once delivery has drained.
	leaseMu      sync.Mutex
	releaseLease func(context.Context)
}

func newServerDeps(
	ctx context.Context, cancel context.CancelFunc, boot *bootstrap,
) *serverDeps {
	deps := &serverDeps{
		ctx: ctx, cancel: cancel, runtime: boot.runtime,
		clients:          boot.clients,
		healthServer:     boot.healthServer,
		dashboardServer:  boot.dashboardServer,
		readiness:        newReadinessCoordinator(boot.healthServer),
		deliveryManager:  boot.deliveryManager,
		securityMonitor:  boot.securityMonitor,
		heartbeat:        boot.heartbeat,
		pipelineProgress: newComponentProgress(boot.clock.Now()),
		threadWake:       boot.threadWake,
		license:          boot.license,
		overlay:          boot.overlay,
		displayName:      boot.displayName,
	}
	if deps.dashboardServer != nil {
		deps.dashboardServer.SetSelf(deps.self.Report)
		wireDashboardBlindSpots(deps.dashboardServer, deps.healthServer)
		if deps.deliveryManager != nil {
			deps.dashboardServer.SetFailedSince(
				deps.deliveryManager.FailedSince)
		}
	}
	return deps
}

// componentSpec names a background component and records whether its failure
// is fatal. The application owns the goroutine and observes the returned
// error; components keep their own domain-specific stop behavior.
type componentSpec struct {
	name           string
	required       bool
	run            func(context.Context) error
	onError        func(error)
	onHealthy      func()
	progress       progressReporter
	startupTimeout time.Duration
	stallTimeout   time.Duration
	// freshStart makes the startup deadline apply until progress is
	// reported after this run began, even if an older report exists.
	freshStart bool
	cleanStop  bool
}

// progressReporter is intentionally a lifecycle-only interface. Domain
// components update it when they synchronize, process work, or complete a
// periodic sweep; the supervisor does not need to understand their internals.
type progressReporter interface {
	LastProgress() time.Time
}

// componentProgress remembers when a component last reported progress. It
// keeps the time exactly as given, monotonic reading included: the
// supervisor subtracts it from the clock's now, and a wall-clock step (an
// NTP correction, a resumed VM) must neither fake nor hide a stall.
type componentProgress struct {
	mu   sync.Mutex
	last time.Time
}

func newComponentProgress(now time.Time) *componentProgress {
	progress := &componentProgress{}
	progress.Touch(now)
	return progress
}

func (p *componentProgress) Touch(now time.Time) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.last = now
	p.mu.Unlock()
}

func (p *componentProgress) LastProgress() time.Time {
	if p == nil {
		return time.Time{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.last
}

func (d *serverDeps) setLeaseRelease(release func(context.Context)) {
	d.leaseMu.Lock()
	d.releaseLease = release
	d.leaseMu.Unlock()
}

func (d *serverDeps) leaseRelease() func(context.Context) {
	d.leaseMu.Lock()
	defer d.leaseMu.Unlock()
	return d.releaseLease
}
