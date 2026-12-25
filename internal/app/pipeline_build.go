package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/alertmanager"
	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/detectors"
	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/flight"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/metrics"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/notification/compose"
	backends "github.com/abahmed/kwatch/internal/observe"
	"github.com/abahmed/kwatch/internal/pipeline"
	"github.com/abahmed/kwatch/internal/safego"
	"github.com/abahmed/kwatch/internal/scope"
	"github.com/abahmed/kwatch/internal/storage"
)

// pipelineBuild holds the pieces runPipeline wires together, so each
// wiring step can be a small method.
type pipelineBuild struct {
	deps      *serverDeps
	state     *storage.Store
	clock     clock.Clock
	model     *inventory.Model
	scope     *scope.Scope
	auditLog  *audit.Logger
	incidents *incident.Manager
	decisions *decisionLog
	// source is set once the typed source exists. The detectors and the
	// incident manager read it through closures, so it may be nil while
	// they are built.
	source *kube.Source
	// dynamic is set with source; the dashboard coverage reads it.
	dynamic *kube.DynamicSource
	// flight records the observations the sources submit (flight.go).
	flight *flight.Recorder
	// evidence submits what investigations read from the metrics
	// backend, through the recorded submit; set before they run
	// (metrics_evidence.go).
	evidence kube.Submit
	// gap is the unmonitored time before this start, for the gap report.
	gap startNotice
	// withheld counts the Pro findings Community does not show.
	withheld *feature.Withheld
	// allSynced is set once every source synced, so the weekly summary reads
	// incidents as they are and not as they were saved.
	allSynced atomic.Bool
	// stats is the kubelet stats poller once it runs (Pro); the
	// dashboard reads its usage history.
	stats *kube.StatsPoller
	// crashLogs reads crashed containers' previous logs and the current
	// logs of running containers whose probe gets an HTTP error status;
	// nil when investigation or its log reads are off
	// (crashLogsEnabled).
	crashLogs *kube.CrashLogRound
	// logKeep holds the last lines of the failed runs crashLogs read,
	// for the investigation's log section once the pod is gone.
	logKeep *kube.LogKeep
	// usual holds the error lines of ready pods (usualLines).
	usual *kube.UsualLines
	// links is the state of the dashboard links in messages; nil
	// without the dashboard.
	links      *dashboardLinks
	routeSteps stepGate // engine steps, for routesSettled
	// detectors is set when the engine is built; the incident manager
	// reads which objects a detector still watches through it.
	detectors *detection.Registry
	// alerts is the Alertmanager receiver's tracker; nil when the
	// receiver is off or the edition does not run it.
	alerts *alertmanager.Tracker
	// observe finds and reads the cluster's metrics and log backends;
	// nil when the edition or configuration leaves them off.
	observe *backends.Detector
	// observeNoted is the backends line last logged (observe_wiring.go).
	observeNoted string
}

// newPipelineBuild builds the model, scope, audit log, incident manager
// and decision log. The caller must call close.
func newPipelineBuild(
	deps *serverDeps, state *storage.Store,
) (*pipelineBuild, error) {
	p := &pipelineBuild{deps: deps, state: state,
		clock: deps.clients.Clock, withheld: feature.NewWithheld()}
	if deps.has(FlightRecorder) {
		p.flight = newFlightRecorder(state, p.clock.Now)
	}
	p.model = inventory.NewModel(inventory.Options{
		EnrichmentSources: kube.EnrichmentSources(),
	})
	findingScope, err := scope.New(
		deps.runtime.Scope(), deps.runtime.Scope().Silences(),
		deps.runtime.Policy().Maintenance().Enabled, p.clock.Now)
	if err != nil {
		return nil, err
	}
	p.scope = findingScope
	auditCfg := deps.runtime.Lifecycle().AuditLog()
	p.auditLog = audit.NewLogger(audit.Config{
		Enabled: auditCfg.Enabled && deps.has(feature.AuditLog),
		Output:  auditCfg.Output,
	})
	p.incidents = incident.NewManager(p.incidentConfig(), newSolver())
	// The pipeline marks a page open when it hands the message over;
	// delivery says when no pager took it after all.
	deps.deliveryManager.AttachPageObserver(func(key string) {
		p.incidents.RecordPaged(key, false)
	})
	p.decisions = newDecisionLog(
		p.auditLog.Record, metrics.DefaultRegistry(), p.incidents.Incidents)
	return p, nil
}

// incidentConfig is the lifecycle configuration of the edition. Without
// the Pro lifecycle there are no flapping incidents, paging rules,
// reminders or hand-overs, and no severity overrides; without change
// correlation the journal links no changes and takes no snapshots.
func (p *pipelineBuild) incidentConfig() incident.Config {
	deps := p.deps
	cfg := p.baseIncidentConfig()
	if deps.has(feature.SeverityOverrides) {
		policy := deps.runtime.Policy()
		cfg.SeverityByReason = policy.SeverityByReason()
		cfg.SeverityByOwnerKind = policy.SeverityByOwnerKind()
	}
	if !deps.has(feature.Flapping) {
		cfg.NoFlapping, cfg.NoPaging = true, true
		cfg.NoReminders, cfg.NoHandover = true, true
	}
	cfg.NoJournalDetail = !deps.has(feature.ChangeCorrelation)
	cfg.OldProblem = deps.runtime.Lifecycle().OldProblem()
	cfg.NonProduction = deps.runtime.Application().NonProduction
	return cfg
}

// close stops the decision log, then the audit log it writes to.
func (p *pipelineBuild) close() {
	p.decisions.closeWithin(decisionLogShutdown, time.After)
	_ = p.auditLog.Close()
}

func (p *pipelineBuild) synced(kind inventory.Kind) bool {
	return p.source != nil && p.source.Complete(kind)
}

// fresh is whether kind's watch still gets through, for the detectors
// that raise from the passage of time alone (Registry.SetFresh). Before
// the source exists nothing is synced, so nothing is evaluated.
func (p *pipelineBuild) fresh(kind inventory.Kind) bool {
	return p.source == nil || p.source.Fresh(kind)
}

// resynced lists the times a stale watch got through again, for the
// explainer; none before the source exists.
func (p *pipelineBuild) resynced() []time.Time {
	if p.source == nil {
		return nil
	}
	return p.source.Resynced()
}

// releaseDiff compares two ReplicaSets once the typed source exists.
func (p *pipelineBuild) releaseDiff(
	before, after inventory.EntityID,
) ([]inventory.FieldChange, bool) {
	if p.source == nil {
		return nil, false
	}
	return p.source.ReleaseDiff(before, after)
}

// newEngine builds the decision engine. Its sink runs on the decision
// loop, so every step hands off without waiting: delivery queues the
// message and the audit entry goes to the decision log's worker.
func (p *pipelineBuild) newEngine() (*pipeline.Engine, error) {
	deps := p.deps
	// Detectors and the engine read sync through the gate: a kind is
	// synced for them once its first list is in the model, not as soon
	// as the source has handed it over.
	gate := pipeline.NewSyncGate(p.synced)
	p.detectors = newDetectorRegistry(gate.Synced, p.fresh,
		deps.entitlements, p.withheld, detectors.WithCertWindow(
			deps.runtime.Lifecycle().CertExpiry()))
	return pipeline.NewEngine(pipeline.Dependencies{
		Model:     p.model,
		Detectors: p.detectors,
		Withheld:  p.withheld,
		Incidents: p.incidents,
		Synced:    gate.Synced,
		Resynced:  p.resynced,

		ReleaseDiff: p.releaseDiff,

		SyncGate: gate, AwaitSync: true,
		Writer: p.newWriter(),
		Sink:   p.recordDecision,
		Clock:  pipelineClock{deps.clients.Clock},
		Store: pipeline.NewIncidentStoreKeeping(p.state,
			incidentRemember(deps.runtime.Lifecycle().State())),
		Investigator: p.newInvestigator(),
		InScope:      pipeline.IncidentScope(p.model, p.scope),
		ScopePending: pipeline.IncidentPending(p.model, p.scope),
		HeldBy:       pipeline.IncidentHold(p.model, p.scope),
		Progress: func() {
			deps.pipelineProgress.Touch(p.clock.Now())
			p.routeSteps.step()
			if deps.dashboardServer != nil {
				deps.dashboardServer.NoteScan()
			}
		},
		Entitlements: deps.entitlements,
		InactivePro:  deps.inactivePro,

		ProDetectorsOff: deps.notice.detectors,
		CommunitySends:  deps.notice.sends,
		Alerting:        alertingState(deps.runtime),
		Observability:   p.observeStatus,
		Gap:             p.gap.gap,
		Notify:          p.notify,
		Restart:         p.gap.restart,
		Audit:           p.recordAudit,
		NoLogLines:      !deps.runtime.Lifecycle().LogLines(),
	})
}

// notify queues the startup message with the gap report; delivery
// never blocks the caller.
func (p *pipelineBuild) notify(report string) {
	if p.gap.message == nil || p.deps.deliveryManager == nil {
		return
	}
	if text, ok := p.gap.message(report); ok {
		p.deps.deliveryManager.Notify(text)
	}
}

// newWriter composes messages for the edition: Community writes the
// category of the cause without its object or proofs, and runbooks
// need Pro. While the Pro
// dashboard is served, messages link to it at the address found in the
// model (dashboard_address.go).
func (p *pipelineBuild) newWriter() compose.Writer {
	app := p.deps.runtime.Application()
	var runbooks map[string]string
	if p.deps.has(feature.Runbooks) {
		runbooks = p.deps.runtime.Policy().Runbooks()
	}
	w := compose.NewWriter(p.deps.clusterName(), runbooks).
		ForEdition(p.deps.entitlements, app.HideProHints)
	w.GitOpsLinks = p.deps.runtime.Policy().GitOpsLinks()
	w.NoLogLines = !p.deps.runtime.Lifecycle().LogLines()
	if p.deps.dashboardServer != nil {
		p.links = &dashboardLinks{
			target: newDashboardTarget(
				p.deps.runtime.Lifecycle().Dashboard().Port),
			model: p.model, seen: p.deps.dashboardServer,
			forbidden: p.routesForbidden, sink: linkSinkOf(p.deps),
			settled: p.routesSettled,
		}
		w.Dashboard = p.links.address
	}
	return w
}

func (p *pipelineBuild) recordDecision(
	_ context.Context, d incident.Decision, m notification.Message,
) {
	p.incidents.StoreDetail(d.Incident.ID, dashboardDetail(d, m))
	klog.V(1).InfoS("pipeline decision", "component", "pipeline",
		"incident", d.Incident.ID, "reason", d.Reason)
	counted := countDecision(metrics.DefaultRegistry(), d)
	p.decisions.record(pipeline.AuditEntry(d, m, p.clock.Now()), counted)
	p.deps.deliveryManager.NotifyIncident(m)
}

// newRunners builds every source and returns the functions that run them.
func (p *pipelineBuild) newRunners(
	engine *pipeline.Engine,
) ([]func(context.Context), error) {
	deps := p.deps
	submit := recordedSubmit(p.flight, engine.Submit)
	p.evidence = submit
	maintenance := deps.runtime.Policy().Maintenance()
	// The dynamic source is built first: the typed source asks it whether
	// the kinds it does not watch itself are synced and verifiable.
	dynamicSource := kube.NewDynamicSource(
		dynamicSourceConfig(deps, submit, maintenance, p.model))
	typed := typedSourceConfig(deps, submit, maintenance, dynamicSource,
		p.digestKey())
	typed.Model = p.model
	source, err := kube.NewSource(typed)
	if err != nil {
		return nil, err
	}
	p.source, p.dynamic = source, dynamicSource
	stats := p.newStatsPoller(submit)
	runners := []func(context.Context){
		source.Run, dynamicSource.Run, p.heapPressureRunner(source),
		func(ctx context.Context) {
			pruneModel(ctx, p.model, p.clock.Now,
				p.incidents.OpenEntities)
		},
		p.syncReporter(engine, p.withSelfChecks(newPipelineSourceHealth(
			deps, source, dynamicSource))),
	}
	runners = append(runners, p.logRunners(submit)...)
	// The kubelet stats and the control plane probes feed detectors
	// that only Pro runs; Community does not read them.
	if deps.has(feature.NodeUsage) {
		runners = append(runners, stats.Run, p.newReleaseRound(submit).Run,
			p.newTrafficRound(submit).Run, p.newStoreRound(submit).Run)
		p.stats = stats
	}
	if deps.has(feature.ControlPlane) {
		runners = append(runners, p.newProber(submit).Run)
	}
	if p.flight != nil {
		runners = append(runners, p.flight.Run)
	}
	if run := p.weeklyRunner(); run != nil {
		runners = append(runners, run)
	}
	probeModel := scopedServices{Reader: p.model, scope: p.scope}
	if active, ok := newActiveProber(deps, probeModel, submit); ok {
		runners = append(runners, active.Run)
	}
	return runners, nil
}

// syncReporter returns the runner that reports source health until ctx
// ends and marks the pipeline ready once the caches have synced.
func (p *pipelineBuild) syncReporter(
	engine *pipeline.Engine, health *sourceHealth,
) func(context.Context) {
	return func(ctx context.Context) {
		// Reports start now, not after the sync: a required kind that is
		// forbidden or missing never syncs, and /health must say why
		// while the pipeline waits.
		synced := make(chan struct{})
		var waiting sync.WaitGroup
		waiting.Add(1)
		go func() {
			defer waiting.Done()
			ok := false
			safego.Do("source-sync-wait", func() {
				ok = p.waitForSync(ctx, engine)
			})
			if ok {
				close(synced)
			}
		}()
		defer waiting.Wait()
		ticker := time.NewTicker(sourceHealthInterval)
		defer ticker.Stop()
		// The first report after the sync sets pipeline readiness from
		// the required kinds; later reports withdraw or restore it.
		health.run(ctx, ticker.C, synced)
	}
}

// waitForSync ends the startup hold once the required kinds synced, then
// waits for the optional ones. It reports false when ctx ended first.
func (p *pipelineBuild) waitForSync(
	ctx context.Context, engine *pipeline.Engine,
) bool {
	// The startup hold ends with the required kinds: a slow or absent
	// optional kind is carried (see Engine.reconcileDowntime) and must
	// not delay the first alerts of a cold start.
	if !p.source.WaitForRequiredSync(ctx) {
		return false
	}
	engine.SourcesSynced()
	ok := p.source.WaitForSync(ctx)
	if ok {
		p.allSynced.Store(true)
	}
	return ok
}

// entitiesOf lists the entities of a kind the model has now.
func entitiesOf(
	model inventory.Reader, kind inventory.Kind,
) func() []inventory.EntityID {
	return func() []inventory.EntityID { return model.Entities(kind) }
}
