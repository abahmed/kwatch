package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/detectors"
	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/pipeline"
	"github.com/abahmed/kwatch/internal/safego"
	"github.com/abahmed/kwatch/internal/storage"
)

// modelPruneInterval and modelRetention bound in-memory change history.
const (
	modelPruneInterval = 10 * time.Minute
	modelRetention     = 2 * time.Hour
)

// runPipeline runs the incident-centric pipeline with its sources until ctx
// ends.
func runPipeline(
	ctx context.Context, deps *serverDeps, state *storage.Store,
	guard *storeGuard, gap startNotice,
) error {
	p, err := newPipelineBuild(deps, state)
	if err != nil {
		return err
	}
	p.gap = gap
	p.incidents.SetAlertIdentity(alertIdentity(ctx, deps))
	defer p.close()
	// Read before close: kwatch's own pod and node as the pipeline stops.
	defer gap.stopped(p.model)
	go p.decisions.run()
	engine, err := p.newEngine()
	if err != nil {
		return err
	}
	if deps.healthServer != nil {
		deps.healthServer.SetStatusSource(engine.Status)
		defer deps.healthServer.SetStatusSource(nil)
	}
	p.initAlerts()
	defer p.wireDashboard(engine)()
	runners, err := p.newRunners(engine)
	if err != nil {
		return err
	}
	if run := p.alertmanagerRunner(engine); run != nil {
		runners = append(runners, run)
	}
	if deps.dashboardServer != nil {
		runners = append(runners,
			p.dashboardResources(), p.dashboardReleases(),
			p.dashboardPush())
	}
	defer p.publishSources()()
	err = runEngine(ctx, runners, func(runCtx context.Context) error {
		err := engine.Run(runCtx)
		if !engine.WriterStopped() {
			guard.abandon()
		}
		return err
	})
	return pipelineExit(ctx, err)
}

// runEngine runs the engine with its sources and returns its error. A
// source that panics ends the run with errSourcePanicked.
func runEngine(
	ctx context.Context, runners []func(context.Context),
	engine func(context.Context) error,
) error {
	runCtx, fail := context.WithCancelCause(ctx)
	defer fail(nil)
	defer startSources(runCtx, runners, fail)()
	err := engine(runCtx)
	if cause := context.Cause(runCtx); errors.Is(cause, errSourcePanicked) {
		return cause
	}
	return err
}

// errSourcePanicked fails the pipeline when one of its input runners
// panicked: that input is dead and is not restarted in place, so the
// supervisor restarts the whole pipeline instead.
var errSourcePanicked = errors.New("pipeline source panicked")

// errFencedWhileLeading is a fenced store while this session's lease is
// still held. Nobody else ends the session then, so it must fail.
var errFencedWhileLeading = errors.New(
	"state fenced while the leader lease is still held")

// pipelineExit turns a fenced store into a clean stop only when the
// session already ended (ctx is done): a newer leader owns the state
// and losing the lease ends this replica's term the normal way. A
// fence while the lease is still held is a failure, otherwise the
// replica would stay ready with no pipeline.
func pipelineExit(ctx context.Context, err error) error {
	if !errors.Is(err, pipeline.ErrFenced) {
		return err
	}
	if ctx.Err() != nil {
		return errComponentCleanStop
	}
	return fmt.Errorf("%w: %w", errFencedWhileLeading, err)
}

// wireDashboard hands the dashboard the pipeline's incidents, status,
// model and delivery records, and returns the function that takes them
// back. It does nothing without a dashboard.
func (p *pipelineBuild) wireDashboard(engine *pipeline.Engine) func() {
	d := p.deps.dashboardServer
	if d == nil {
		return func() {}
	}
	m := p.deps.deliveryManager
	d.SetIncidents(p.incidents)
	d.SetStatus(engine.Status)
	d.SetDeliveryHealth(dashboardHealth(m))
	d.SetModel(p.model)
	d.SetDeliveryTrail(dashboardTrail(m))
	d.SetDeliveryDetail(dashboardDeliveryDetail(m))
	d.SetGitOpsLinks(p.deps.runtime.Policy().GitOpsLinks())
	if p.alerts != nil {
		d.SetAlerts(p.alerts)
	}
	return func() {
		d.SetAlerts(nil)
		d.SetDeliveryDetail(nil)
		d.SetDeliveryTrail(nil)
		d.SetModel(nil)
		d.SetDeliveryHealth(nil)
		d.SetStatus(nil)
		d.SetIncidents(nil)
	}
}

// publishSources hands what the sources know to the readers outside the
// session (the dashboard and kwatch's self report) and returns the
// function that withdraws it. It runs after newRunners.
func (p *pipelineBuild) publishSources() (withdraw func()) {
	deps := p.deps
	deps.self.set(p.selfReport)
	dash := deps.dashboardServer
	if dash != nil {
		dash.SetCoverage(p.dashboardCoverage())
		if p.stats != nil {
			dash.SetUsageHours(p.stats.UsageHours)
		}
	}
	return func() {
		if dash != nil {
			dash.SetUsageHours(nil)
			dash.SetCoverage(nil)
		}
		deps.self.set(nil)
	}
}

// newPipelineSourceHealth reports source diagnostics to /health when the
// health server exists.
func newPipelineSourceHealth(
	deps *serverDeps, source *kube.Source, dynamic *kube.DynamicSource,
) *sourceHealth {
	var sink sourceStatusSink
	if deps.healthServer != nil {
		sink = deps.healthServer
	}
	health := newSourceHealth(sink, source).withReadiness(
		func(ready bool) {
			deps.readiness.setCurrent("pipeline", ready)
		}).withHandlerPanics(kubeclient.HandlerPanics)
	if deps.healthServer != nil {
		health.withCoverage(coveragePublisher{
			sink: deps.healthServer, typed: source, dynamic: dynamic,
		})
	}
	return health
}

// startSources runs every source under a child context and returns a stop
// function that cancels them and waits for all to return, so none outlives
// the engine.
func startSources(
	ctx context.Context, runners []func(context.Context),
	fail context.CancelCauseFunc,
) (stop func()) {
	sourceCtx, cancel := context.WithCancel(ctx)
	var background sync.WaitGroup
	for _, run := range runners {
		background.Add(1)
		go func() {
			defer background.Done()
			// A panicking source is logged and counted, then fails
			// the pipeline: a dead input is not restarted in place.
			err := safego.Run("pipeline-source", func() error {
				run(sourceCtx)
				return nil
			})
			if err != nil {
				safego.Report(err)
				fail(fmt.Errorf("%w: %w", errSourcePanicked, err))
			}
		}()
	}
	return func() {
		cancel()
		background.Wait()
	}
}

// newDetectorRegistry builds the production registry from the shared
// default detector set, so production, replay and scenarios all run the
// same detectors. Only the detectors the edition is entitled to are
// registered; a nil e is Community. The Pro findings Community
// withholds are counted in withheld (optional). fresh is whether a
// synced kind's watch still gets through (kube.Source.Fresh); nil
// treats every kind as fresh.
func newDetectorRegistry(
	synced, fresh func(inventory.Kind) bool, e feature.Entitlements,
	withheld *feature.Withheld, opts ...detectors.Option,
) *detection.Registry {
	r := detection.NewRegistry(synced,
		detectors.Entitled(e, withheld, opts...)...)
	r.SetFresh(fresh)
	return r
}

// pruneModel drops old change history every modelPruneInterval, keeping
// the tombstones of the objects open lists (the open incidents'). Expired
// baselines are removed by the pipeline's history writer, the only
// goroutine that writes baselines, so a delete never races a save.
func pruneModel(
	ctx context.Context, model *inventory.Model, now func() time.Time,
	open func() []inventory.EntityID,
) {
	ticker := time.NewTicker(modelPruneInterval)
	defer ticker.Stop()
	var health modelHealthLog
	// A panic loses that pass only; the next tick prunes again.
	pass := func(prune bool) {
		safego.Do("model-prune", func() {
			if prune {
				pruneOnce(model, now(), open)
			}
			health.log(model, now())
		})
	}
	pass(false)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pass(true)
		}
	}
}

// pruneOnce drops notes older than modelRetention and changes and health
// marks older than inventory.ChangeRetention, the day a restart restores.
// It leaves baselines alone, and the tombstones of the objects open
// names, when it is not nil.
func pruneOnce(
	model *inventory.Model, now time.Time, open func() []inventory.EntityID,
) {
	if open != nil {
		model.HoldTombstones(open())
	}
	model.PruneKeeping(now.Add(-modelRetention),
		now.Add(-inventory.ChangeRetention))
}

// pipelineClock adapts the application clock to the pipeline's timer needs.
type pipelineClock struct {
	now interface{ Now() time.Time }
}

func (c pipelineClock) Now() time.Time { return c.now.Now() }

// timerClock is a clock that can also create timers, such as
// clock.RealClock or a test clock.
type timerClock interface {
	After(time.Duration) <-chan time.Time
}

// After uses the injected clock's timers when it has them, so a test
// clock controls pipeline waits too; otherwise it uses real time.
func (c pipelineClock) After(d time.Duration) <-chan time.Time {
	if timers, ok := c.now.(timerClock); ok {
		return timers.After(d)
	}
	return time.After(d)
}

// newActiveProber builds user-configured probes from the probe monitor
// configuration, when enabled.
func newActiveProber(
	deps *serverDeps, model inventory.Reader, submit kube.Submit,
) (*kube.ActiveProber, bool) {
	cfg := deps.runtime.ActiveProbe()
	if !cfg.Enabled || !deps.has(feature.ActiveProbes) {
		return nil, false
	}
	targets := probeTargets(cfg)
	excluded := map[string]bool{}
	for _, ns := range cfg.ExcludeNamespaces {
		excluded[ns] = true
	}
	logSlowDetectionOff(cfg)
	probe := kube.ActiveProbeConfig{
		Targets: targets, AutoServices: cfg.AutoServices, Excluded: excluded,
		AutoDependencies: cfg.AutoDependencies,
		DependencyTLS:    cfg.DependencyTLS,
		SlowConnect: time.Duration(cfg.DependencySlowMs) *
			time.Millisecond,
		Interval:         time.Duration(cfg.IntervalSeconds) * time.Second,
		Timeout:          time.Duration(cfg.TimeoutSeconds) * time.Second,
		FailureThreshold: cfg.FailureThreshold,
		// Probes use their own client: the provider proxy and CA bundle
		// are for alert traffic, not in-cluster endpoints.
		HTTPClient: deps.clients.ProbeHTTP,
		Resolver:   deps.clients.Resolver,
		Model:      model,
		Now:        deps.clients.Clock.Now,
		Submit:     submit,
	}
	return kube.NewActiveProber(probe), true
}

// probeTargets lists the configured probes. A target the KwatchConfig
// added is restricted: it must not reach loopback, link-local or
// metadata addresses, though in-cluster addresses are fine.
func probeTargets(cfg config.ActiveProbeMonitor) []kube.ProbeTarget {
	var targets []kube.ProbeTarget
	for _, t := range cfg.HTTP {
		targets = append(targets, kube.ProbeTarget{
			Name: t.Name, URL: t.URL, ExpectedStatus: t.ExpectedStatus,
			LatencyWarningMs:  t.LatencyWarningMs,
			LatencyCriticalMs: t.LatencyCriticalMs,
			Restricted:        t.FromOverlay,
		})
	}
	for _, t := range cfg.TCP {
		targets = append(targets, kube.ProbeTarget{
			Name: t.Name, Address: t.Address, Restricted: t.FromOverlay})
	}
	for _, t := range cfg.DNS {
		targets = append(targets, kube.ProbeTarget{Name: t.Name, Host: t.Host})
	}
	return targets
}

// maintenanceAnnotations is empty when maintenance holds are disabled, so
// the source records nothing.
func maintenanceAnnotations(
	m config.MaintenanceConfig,
) kube.MaintenanceAnnotations {
	if !m.Enabled {
		return kube.MaintenanceAnnotations{}
	}
	return kube.MaintenanceAnnotations{
		On: m.Annotation, Until: m.UntilAnnotation,
	}
}
