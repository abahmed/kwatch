package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/metrics"
)

// The callbacks leader election runs when leadership starts, ends or moves.

type leaderCallbacks struct {
	parent         context.Context
	deps           *serverDeps
	identity       string
	cancelElection context.CancelFunc
	activeRunner   activeComponentRunner
	activeErrors   chan error
	activeDone     chan struct{}
	// sessionWait bounds the wait for the session to stop; zero uses
	// activeSessionWait.
	sessionWait time.Duration
	// mu orders onStartedLeading against onStoppedLeading. client-go runs
	// onStartedLeading in a goroutine and onStoppedLeading as Run returns,
	// so a session could otherwise start after Run returned and nobody
	// would wait for it. Once stopped is set no session starts.
	mu             sync.Mutex
	stopped        bool
	started        atomic.Bool
	epoch          atomic.Int64
	takeovers      atomic.Int64
	observedLeader atomic.Bool
	// standbyWarned records that the replica limit warning was logged.
	standbyWarned atomic.Bool
	// renewalNanos is the newest Lease write, kept so the "leader" status
	// starts with the acquire write that came before the callback.
	renewalNanos atomic.Int64
	// ended is set when this pod stopped the elector itself (endElection);
	// an elector that returned without it lost the Lease.
	ended atomic.Bool
	// gaveUp is set when the session start failed on an outage and this
	// pod ended its term while it still held the Lease.
	gaveUp atomic.Bool
	// startFailed is set when the session ended before its components
	// started; the next rejoin then backs off (rejoinBackoff).
	startFailed atomic.Bool
}

func (c *leaderCallbacks) callbacks() leaderelection.LeaderCallbacks {
	return leaderelection.LeaderCallbacks{
		OnStartedLeading: c.onStartedLeading,
		OnStoppedLeading: c.onStoppedLeading,
		OnNewLeader:      c.onNewLeader,
	}
}

func (c *leaderCallbacks) onStartedLeading(leaderCtx context.Context) {
	if !c.markStarted() {
		return
	}
	checkingLicense(c.deps)
	currentEpoch := c.epoch.Add(1)
	if c.deps.readiness != nil {
		c.deps.readiness.begin(
			currentEpoch, c.deps.deliveryManager.HasProviders(),
		)
	}
	metrics.DefaultRegistry().LeadershipAcquisitions.Add(1)
	c.deps.healthServer.SetReady(false)
	takeoverCount := c.takeovers.Load()
	if currentEpoch > 1 || c.observedLeader.Load() {
		takeoverCount = c.takeovers.Add(1)
	}
	c.deps.healthServer.SetLeadership(health.LeadershipStatus{
		Role:          "leader",
		Identity:      c.identity,
		Epoch:         currentEpoch,
		AcquiredAt:    c.deps.clients.Clock.Now(),
		TakeoverCount: takeoverCount,
		LastRenewal:   c.lastRenewal(),
	})
	if currentEpoch > 1 || c.observedLeader.Load() {
		metrics.DefaultRegistry().LeaderTakeovers.Add(1)
	}
	c.settle(leaderCtx, c.activeRunner(leaderCtx, c.deps))
	close(c.activeDone)
}

// markStarted records that the session starts, unless election already
// stopped, in which case it reports false and the session never runs.
func (c *leaderCallbacks) markStarted() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return false
	}
	c.started.Store(true)
	return true
}

func (c *leaderCallbacks) onStoppedLeading() {
	c.mu.Lock()
	c.stopped = true
	started := c.started.Load()
	c.mu.Unlock()
	if !started {
		return
	}
	// A session that ended for a license change is a planned
	// rebuild, not a lost Lease; nor is a term this pod gave up.
	loss := c.parent.Err() == nil && !c.deps.licenseRestart.Load() &&
		!c.gaveUp.Load()
	if loss {
		metrics.DefaultRegistry().LeadershipLosses.Add(1)
	}
	if c.deps.readiness != nil {
		c.deps.readiness.end(c.epoch.Load())
	}
	c.deps.healthServer.SetReady(false)
	reason := "shutdown"
	if loss {
		reason = "leadership_lost"
	}
	// The session may still be draining delivery when this runs; it caps
	// the drain by the last renewal, so the stopped status keeps it.
	var lastRenewal time.Time
	if status := c.deps.healthServer.LeadershipStatus(); status != nil {
		lastRenewal = status.LastRenewal
	}
	c.deps.healthServer.SetLeadership(health.LeadershipStatus{
		Role: "stopped", Identity: c.identity, LossReason: reason,
		LastRenewal: lastRenewal,
	})
}

// onNewLeader reports who holds the Lease. client-go runs it in its own
// goroutine, so it can arrive after this pod became leader or stopped. It
// holds c.mu while it checks and writes, so it can never overwrite the
// "leader" or "stopped" status that markStarted and onStoppedLeading
// protect.
func (c *leaderCallbacks) onNewLeader(newLeader string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.started.Load() || c.stopped {
		return
	}
	role := "starting"
	if newLeader != "" && newLeader != c.identity {
		c.observedLeader.Store(true)
		c.warnStandby(newLeader)
		// The leader owns the license; a standby is available without it.
		setLicenseLine(c.deps, "")
		if c.deps.replicas != nil {
			role = "standby"
		}
	}
	c.deps.healthServer.SetLeadership(health.LeadershipStatus{
		Role: role, Identity: newLeader,
	})
}

func (c *leaderCallbacks) lastRenewal() time.Time {
	if nanos := c.renewalNanos.Load(); nanos != 0 {
		return time.Unix(0, nanos)
	}
	return time.Time{}
}

func (c *leaderCallbacks) recordRenewal(renewal time.Time) {
	c.renewalNanos.Store(renewal.UnixNano())
	c.deps.healthServer.SetLeadershipRenewal(renewal)
}

// warnStandby logs once that this replica waits as a standby. kwatch
// runs one leader; the others keep a copy and wait to take over.
func (c *leaderCallbacks) warnStandby(leader string) {
	if !c.standbyWarned.CompareAndSwap(false, true) {
		return
	}
	if c.deps.replicas != nil {
		klog.InfoS("this replica is a standby: it keeps a copy of the "+
			"leader's state and takes over when the leader is gone",
			"identity", c.identity, "leader", leader)
		return
	}
	klog.InfoS("this replica is an idle standby: kwatch runs as one "+
		"pod, and extra replicas only wait to take over",
		"identity", c.identity, "leader", leader)
}
