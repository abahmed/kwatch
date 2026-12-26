package app

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/license"
	"github.com/abahmed/kwatch/internal/storage"
	"github.com/abahmed/kwatch/internal/version"
)

// licenseStopWait bounds how long ending a session waits for the license
// goroutines, so a stuck network call cannot hold the state file open.
const licenseStopWait = 5 * time.Second

// licenseSession is the license manager of one leader session. The leader
// owns it: standbys never contact the license server.
type licenseSession struct {
	deps *serverDeps
	disk diskState
	mgr  *license.Manager
	// broken is set when licensing failed to start (startManager).
	broken  bool
	tracker *renewTracker
	updates <-chan license.Status
	now     func() time.Time
	// send delivers a message to the alert providers.
	send func(string)
	// watching is whether this session monitors the cluster. It is
	// settled once: a license that changes it ends the session.
	watching bool

	cur atomic.Pointer[license.Status]
	// line is the license line last logged.
	line string

	restartOnce sync.Once
	restart     chan struct{}
	stopOnce    sync.Once
	wg          sync.WaitGroup
	// restartWait paces the loop's restart after a panic; nil is a timer.
	restartWait func(context.Context, time.Duration) bool
}

// startLicense creates the manager and, when a key is set, runs the first
// activation or renewal before returning (bounded by the setup's initial
// sync timeout), so the session knows whether it may monitor. It returns
// nil when licensing is not wired in, which only a hand-built serverDeps
// in a test does. With no key it makes no network call and writes no
// Secret.
func startLicense(
	ctx context.Context, deps *serverDeps, disk diskState,
) *licenseSession {
	setup := deps.license
	if setup == nil {
		return nil
	}
	l := &licenseSession{
		deps: deps, disk: disk, now: setup.clock(deps.clients.Clock.Now),
		restart: make(chan struct{}),
	}
	l.tracker = &renewTracker{now: l.now}
	if deps.deliveryManager != nil {
		l.send = deps.deliveryManager.Notify
	}
	st := l.startManager(ctx, setup)
	l.watching = mayWatch(st)
	l.record(st)
	if deps.healthServer != nil {
		deps.healthServer.SetLicenseSource(l.view)
	}
	return l
}

// startManager starts the manager and returns the first status. A panic in
// it must not end the process again and again and with it the monitoring
// of a registered cluster: this session then watches without it, and the
// next start tries again.
func (l *licenseSession) startManager(
	ctx context.Context, setup *licenseSetup,
) (st license.Status) {
	defer func() {
		if r := recover(); r != nil {
			klog.ErrorS(fmt.Errorf("panic: %v", r),
				"licensing failed to start", "component", "license")
			l.broken = true
			st = license.Status{State: license.StateGrace, At: l.now(),
				Reason: "licensing failed to start"}
			if setup.key == "" {
				st.State = license.StateNoKey
			}
		}
	}()
	l.mgr = license.NewManager(l.managerConfig(setup))
	l.updates = l.mgr.Subscribe()
	l.mgr.Start(ctx)
	return l.mgr.Status()
}

// mayWatch reports whether kwatch monitors with this license status.
func mayWatch(st license.Status) bool {
	return st.State.Watching() || watchOverride()
}

// watch runs until ctx ends: it follows the manager, keeps metrics and
// /status current, sends the messages and, when the license starts or
// stops allowing kwatch to watch, ends the session once.
func (l *licenseSession) watch(ctx context.Context) {
	if l == nil || l.broken {
		return
	}
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		l.keepLoop(ctx)
	}()
}

func (l *licenseSession) loop(ctx context.Context, ready func()) {
	tick := time.NewTicker(l.deps.license.tickEvery())
	defer tick.Stop()
	var debounce *time.Timer
	var fire <-chan time.Time
	stopDebounce := func() {
		if debounce != nil {
			debounce.Stop()
			debounce, fire = nil, nil
		}
	}
	defer stopDebounce()
	observe := func(st license.Status) {
		l.record(st)
		l.notify(st)
		switch {
		case mayWatch(st) == l.watching:
			stopDebounce()
		case debounce == nil:
			debounce = time.NewTimer(l.settleDelay())
			fire = debounce.C
		}
	}
	observe(l.mgr.Status())
	ready() // a loop that panics before here backs off (keepLoop)
	for {
		select {
		case <-ctx.Done():
			return
		case st := <-l.updates:
			observe(st)
		case <-tick.C:
			l.mgr.CheckDeactivated(ctx)
			l.mgr.CheckMove(ctx)
			observe(l.mgr.Status())
		case <-fire:
			debounce, fire = nil, nil
			st := l.mgr.Status()
			l.record(st)
			if mayWatch(st) != l.watching {
				l.requestRestart(st)
				return
			}
		}
	}
}

// settleDelay is how long a changed license must hold before the session
// restarts for it. A cluster that waits to be watched does not wait.
func (l *licenseSession) settleDelay() time.Duration {
	if !l.watching {
		return 0
	}
	return l.deps.license.settleTime()
}

// requestRestart ends the session, once, so the next one starts or stops
// monitoring.
func (l *licenseSession) requestRestart(st license.Status) {
	l.restartOnce.Do(func() {
		klog.InfoS("the license changed whether kwatch watches this "+
			"cluster; restarting the session", "component", "license",
			"watch", mayWatch(st), "state", string(st.State),
			"lid", st.LID)
		l.deps.licenseRestart.Store(true)
		close(l.restart)
	})
}

// restarted is closed when the license asked for a new session. It is nil
// (never ready) without licensing.
func (l *licenseSession) restarted() <-chan struct{} {
	if l == nil {
		return nil
	}
	return l.restart
}

// idle reports a session that must not monitor the cluster.
func (l *licenseSession) idle() bool { return l != nil && !l.watching }

// stop waits for the license goroutines, bounded. The caller has already
// cancelled the session context.
func (l *licenseSession) stop() {
	if l == nil {
		return
	}
	l.stopOnce.Do(func() {
		done := make(chan struct{})
		go func() {
			l.wg.Wait()
			if !l.broken {
				l.mgr.Wait()
			}
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(licenseStopWait):
			recordShutdownTimeout("license")
		}
		if l.deps.healthServer != nil {
			l.deps.healthServer.SetLicenseSource(nil)
		}
	})
}

func sleepLicense(ctx context.Context, d time.Duration) error {
	if !sleepOrDone(ctx, d) {
		return ctx.Err()
	}
	return nil
}

// closeEarly ends a session that built no components: it stops the license
// goroutines, then closes the state file they write to.
func closeEarly(
	cancel context.CancelFunc, lic *licenseSession, state *storage.Store,
) {
	cancel()
	lic.stop()
	closeStore(state)
}

// managerConfig builds the manager's configuration. The network side is
// set up only with a key: without one nothing reads Kubernetes for the
// license and nothing is written.
func (l *licenseSession) managerConfig(setup *licenseSetup) license.Config {
	deps := l.deps
	cfg := license.Config{
		Key:         setup.key,
		Verifier:    setup.verifier,
		Version:     version.Short(),
		Now:         l.now,
		ClockAnchor: setup.clockAnchor(),
		Sleep: func(ctx context.Context, d time.Duration) error {
			l.tracker.scheduled(d)
			return sleepLicense(ctx, d)
		},
		LeaseStore:         boltLeaseStore{disk: l.disk},
		InitialSyncTimeout: setup.syncTimeout(),
		Loaded:             l.loaded,
	}
	if setup.key == "" || deps.clients.Kubernetes == nil {
		return cfg
	}
	kube := deps.clients.Kubernetes
	cfg.Client = &license.Client{
		Endpoint:  setup.endpoint,
		HTTP:      licenseHTTPClient(deps.clients.PlatformHTTP, l.tracker),
		UserAgent: "kwatch-license/1",
	}
	instances := kubeInstanceStore{
		client: kube, namespace: kubeclient.GetNamespace(),
	}
	cfg.InstanceStore = instances
	cfg.LeaseStore = newMirroredLeaseStore(l.disk, kube, setup.verifier)
	cfg.KubeSystemUID = kubeSystemUID(kube)
	cfg.NodeCount = nodeCount(kube)
	// The cluster id is derived from the live kube-system UID on every
	// use. It never falls back to a random or stored id: a wrong id would
	// bind the license to a phantom cluster and read as a conflict later.
	cfg.ClusterUUIDFrom = clusterIDFromUID
	cfg.DeactivatedAt = instances.DeactivatedAt
	cfg.MoveRequestedAt = instances.MoveRequestedAt
	cfg.MoveFinished = instances.FinishMove
	cfg.ProcessStart = setup.processStartTime()
	return cfg
}
