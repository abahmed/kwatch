package app

import (
	"context"
	"errors"
	"time"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/license"
	"github.com/abahmed/kwatch/internal/safego"
)

// errLicenseChanged ends a leader session whose license started or stopped
// allowing kwatch to watch the cluster. The application then rebuilds in
// process (see RunWithClock).
var errLicenseChanged = errors.New("license changed")

// Default licensing timings. Tests shorten them through licenseSetup.
const (
	// licenseInitialSync bounds the first activation before components
	// are built.
	licenseInitialSync = 10 * time.Second
	// licenseSettle is how long a license that no longer allows
	// monitoring must hold before the session stops for it.
	licenseSettle = 30 * time.Second
	// licenseTick re-evaluates the license against the clock, which is
	// what moves it into grace or expiry between renewals.
	licenseTick = time.Minute
)

// licenseSetup is the licensing wiring of one application run. A nil
// setup (a hand-built serverDeps in a test) runs without licensing.
type licenseSetup struct {
	key      string
	endpoint string
	// verifier is nil in production, which trusts the compiled-in keys.
	// Tests inject their own; no other path can add a trusted key.
	verifier    *license.Verifier
	initialSync time.Duration
	settle      time.Duration
	tick        time.Duration
	// processStart is when this process started, taken from the
	// application clock once and kept across in-process rebuilds. A
	// deactivation marker older than it was made for a previous run of
	// the pod.
	processStart time.Time
	// now replaces the application clock for licensing; tests only.
	now func() time.Time
}

func (s *licenseSetup) processStartTime() time.Time {
	return s.processStart
}

func (s *licenseSetup) syncTimeout() time.Duration {
	if s.initialSync > 0 {
		return s.initialSync
	}
	return licenseInitialSync
}

// settleTime is licenseSettle, or the test's.
func (s *licenseSetup) settleTime() time.Duration {
	if s.settle > 0 {
		return s.settle
	}
	return licenseSettle
}

// clock is the licensing clock: the application's, unless a test set one.
func (s *licenseSetup) clock(app func() time.Time) func() time.Time {
	if s.now != nil {
		return s.now
	}
	return app
}

// clockAnchor starts licensing time at the process start, so a rebuild
// does not pick up a wall clock that jumped since. A test clock is not
// the one the process start was read from.
func (s *licenseSetup) clockAnchor() time.Time {
	if s.now != nil {
		return time.Time{}
	}
	return s.processStart
}

func (s *licenseSetup) tickEvery() time.Duration {
	if s.tick > 0 {
		return s.tick
	}
	return licenseTick
}

// newLicenseSetup reads the license settings from the runtime snapshot.
func newLicenseSetup(
	runtime config.RuntimeConfig, processStart time.Time,
) *licenseSetup {
	cfg := runtime.Lifecycle().License()
	endpoint := cfg.Endpoint
	if endpoint == "" {
		endpoint = license.DefaultEndpoint
	}
	return &licenseSetup{
		key: cfg.Key, endpoint: endpoint, processStart: processStart,
	}
}

// keepLoop runs the session's loop until ctx ends or it asked for a
// restart. A panic in it (a notice, a status no code expected) must not
// end the process, because licensing never takes monitoring down: it is
// logged and counted, and the loop starts again from the manager's
// current state, which still rests on the cached lease. The loop is
// ready only once it observed the license: one that panics at its
// start backs off and, after a few failures, shows on /health.
func (l *licenseSession) keepLoop(ctx context.Context) {
	safego.Keep(ctx, "license", func(ready func()) error {
		l.loop(ctx, ready)
		return nil
	}, safego.Options{Wait: l.restartWait, Sick: l.loopSick})
}

// loopSick shows on /health a loop that keeps failing. Its recovery
// needs nothing here: the loop's first observation records the
// license's own status.
func (l *licenseSession) loopSick(sick bool) {
	if !sick || l.deps == nil || l.deps.healthServer == nil {
		return
	}
	l.deps.healthServer.SetComponentStatus(licenseComponent, "degraded",
		"license_loop_failing", false)
}
