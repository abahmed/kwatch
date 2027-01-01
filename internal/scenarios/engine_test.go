package scenarios

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/detectors"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification/compose"
	"github.com/abahmed/kwatch/internal/pipeline"
	"github.com/abahmed/kwatch/internal/pipeline/announce"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
	"github.com/abahmed/kwatch/internal/scope"
)

// scenarioCluster is the cluster name scenario messages carry, so every
// verdict covers the cluster tag the composer adds for a named cluster.
const scenarioCluster = "prod-eu-1"

// newDependencies builds fresh engine state composed the way the
// application composes it (internal/app/pipeline.go): the production
// detectors, solver, severity overrides, runbooks, scope and writer with
// a cluster name, plus a store. Every kind counts as synced: the
// simulated cluster lists everything it holds. Kinds in unobservable
// were never synced, as when kwatch lacks the permission to list them:
// detectors skip them, nothing is verifiable there, and a reference to
// one reads "I can't see secrets in shop", not "does not exist".
//
// One part of production is left out on purpose: the Investigator. Its
// reads run on worker goroutines, and a replay cannot order their
// results against the simulated clock, so verdicts would change from
// run to run. Investigation evidence is covered by the pipeline tests.
func newDependencies(unobservable ...inventory.Kind) pipeline.Dependencies {
	return composeDependencies(kindSet(unobservable), nil,
		explain.Ablation{})
}

// newDependenciesLosingSight is newDependencies for kinds that were
// visible and then lost, as when a permission is revoked mid-run: the
// kinds stay synced, so observations keep arriving, but kwatch can no
// longer verify them. A finding that disappears there is missing data,
// not a recovery.
func newDependenciesLosingSight(
	lost ...inventory.Kind,
) pipeline.Dependencies {
	return composeDependencies(nil, kindSet(lost), explain.Ablation{})
}

// newDependenciesStale is newDependencies for a watch that was stale for
// a while (replay.Options.Stale): the detectors that raise from time alone
// wait, and nothing read from the stale cache is verifiable, until the
// window ends with the relist. A nil window is newDependencies.
func newDependenciesStale(
	w *replay.StaleWindow, unobservable ...inventory.Kind,
) pipeline.Dependencies {
	return composeStale(kindSet(unobservable), nil, w,
		ablated{explain.NewSolver(), explain.Ablation{}})
}

// newAblatedDependencies is newDependencies with parts of the
// root-cause scoring switched off, for the scorecard's mutation check.
func newAblatedDependencies(a explain.Ablation) pipeline.Dependencies {
	return composeDependencies(nil, nil, a)
}

// hiddenKinds lists the kinds the label says kwatch never syncs.
func (e expectation) hiddenKinds() []inventory.Kind {
	kinds := make([]inventory.Kind, 0, len(e.Hidden))
	for _, name := range e.Hidden {
		kinds = append(kinds, inventory.Kind(name))
	}
	return kinds
}

func kindSet(kinds []inventory.Kind) map[inventory.Kind]bool {
	set := map[inventory.Kind]bool{}
	for _, kind := range kinds {
		set[kind] = true
	}
	return set
}

// composeDependencies is the one place the engine is wired for a
// replay. neverSynced and lost are the unobservable kinds of the two
// models above; ablation is the zero value outside the mutation check.
func composeDependencies(
	neverSynced, lost map[inventory.Kind]bool, ablation explain.Ablation,
) pipeline.Dependencies {
	return composeWithExplainer(neverSynced, lost,
		ablated{explain.NewSolver(), ablation})
}

// composeWithExplainer is composeDependencies with the explainer given,
// so a test can watch every solve (see rule_firing_test.go).
func composeWithExplainer(
	neverSynced, lost map[inventory.Kind]bool, explainer incident.Explainer,
) pipeline.Dependencies {
	return composeStale(neverSynced, lost, nil, explainer)
}

// composeStale is composeWithExplainer with a stale window: the
// registry's Fresh and the incident configuration's Verifiable read it,
// as production reads kube.Source.Fresh (app/pipeline_incident_config.go).
func composeStale(
	neverSynced, lost map[inventory.Kind]bool, stale *replay.StaleWindow,
	explainer incident.Explainer,
) pipeline.Dependencies {
	synced := func(kind inventory.Kind) bool { return !neverSynced[kind] }
	policy := config.RuntimeConfigFor(config.DefaultConfig()).Policy()
	model := inventory.NewModel(inventory.Options{})
	registry := detection.NewRegistry(synced, appDetectors()...)
	if stale != nil {
		registry.SetFresh(stale.Fresh)
	}
	return pipeline.Dependencies{
		Model:     model,
		Detectors: registry,
		Incidents: incident.NewManager(incident.Config{
			SeverityByReason:    policy.SeverityByReason(),
			SeverityByOwnerKind: policy.SeverityByOwnerKind(),
			Verifiable: func(kind inventory.Kind) bool {
				return !neverSynced[kind] && !lost[kind] &&
					stale.Fresh(kind)
			},
			// A fixed nonce keeps incident IDs, and the order of
			// incidents announced at the same moment, reproducible.
			IDNonce: "5c3e",
			// kwatch's own namespace and Deployment, as the chart's
			// POD_NAMESPACE and POD_NAME give them.
			OwnNamespace: "kwatch",
			OwnWorkload:  "kwatch",
			// The default old-problem horizon, as the app sets it.
			OldProblem: config.RuntimeConfigFor(
				config.DefaultConfig()).Lifecycle().OldProblem(),
		}, explainer),
		Synced:   synced,
		Resynced: stale.Resynced,
		Writer:   compose.NewWriter(scenarioCluster, policy.Runbooks()),
		Store:    &memoryStore{},
		InScope:  pipeline.IncidentScope(model, defaultScope()),
		HeldBy:   pipeline.IncidentHold(model, defaultScope()),
	}
}

// ablated solves with the parts of the scoring the mutation check
// switched off.
type ablated struct {
	solver   *explain.Solver
	ablation explain.Ablation
}

func (a ablated) Solve(
	s explain.Snapshot, dirty []inventory.EntityID,
) []explain.Area {
	s.Ablation = a.ablation
	return a.solver.Solve(s, dirty)
}

// Due passes the solver's timer through, so a rule that waits for a
// time to pass decides on time in a replay, as it does in production.
func (a ablated) Due(now time.Time) bool {
	return a.solver.Due(now)
}

// appDetectors is the production detector set.
func appDetectors() []detection.Detector {
	return detectors.Default()
}

// maintenanceKey is the annotation that holds an object's incidents
// back, as the default configuration names it.
const maintenanceKey = "kwatch.dev/maintenance"

// defaultScope is the finding scope of the default configuration. It
// has no silences, and honours the maintenance annotation without an
// expiry, so its clock is never read.
func defaultScope() *scope.Scope {
	runtime := config.RuntimeConfigFor(config.DefaultConfig())
	s, err := scope.New(runtime.Scope(), runtime.Scope().Silences(),
		true, func() time.Time { return time.Time{} })
	if err != nil {
		panic("scenarios: default scope: " + err.Error())
	}
	return s
}

// memoryStore is the engine's incident store, in memory. Replays start
// empty and never restart, so it only has to accept writes. Unless cold,
// it says a startup summary was already sent: a replay without a sync
// is a session that is already running.
type memoryStore struct {
	mu    sync.Mutex
	saves int
	cold  bool
}

// withSync gives deps a store that starts cold when opts signal a sync,
// so the startup summary waits for it like a new installation's.
func withSync(
	deps pipeline.Dependencies, opts replay.Options,
) pipeline.Dependencies {
	deps.Store = &memoryStore{cold: !opts.SyncAt.IsZero()}
	return deps
}

func (m *memoryStore) LoadIncidents() ([]incident.Record, error) {
	return nil, nil
}

func (m *memoryStore) SaveIncidents([]incident.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saves++
	return nil
}

func (m *memoryStore) LoadFingerprints() (map[string]string, error) {
	return nil, nil
}

func (m *memoryStore) SaveFingerprints(map[string]any) error { return nil }

func (m *memoryStore) LoadStartup() (announce.StartupState, bool, error) {
	if m.cold {
		return announce.StartupState{}, false, nil
	}
	return announce.StartupState{Complete: true}, true, nil
}

func (m *memoryStore) SaveStartup(announce.StartupState) error { return nil }

// replayLog runs a log through a fresh engine.
func replayLog(
	t testing.TB, log replay.Log, opts replay.Options,
) replay.Result {
	t.Helper()
	result, err := replay.Run(context.Background(), log,
		withSync(newDependencies(), opts), opts)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// reportedIncidents returns the incidents a replay told people about,
// first announced first, each in its final state. An incident superseded
// by a revised cause is reported as the incident that took it over.
// Incidents announced only inside a startup summary count too.
func reportedIncidents(result replay.Result) []reported {
	final := map[string]incident.Incident{}
	for _, p := range result.Incidents {
		final[p.ID] = p
	}
	first := map[string]time.Time{}
	loudest := loudestTiers(result)
	// The earliest time wins: an incident listed in a roll-up was heard
	// then, not when its first message of its own came later.
	note := func(id string, at time.Time) {
		if seen, ok := first[id]; id != "" && (!ok || at.Before(seen)) {
			first[id] = at
		}
	}
	for i, d := range result.Decisions {
		note(d.Incident.ID, result.Times[i])
		final[d.Incident.ID] = latest(final[d.Incident.ID], d.Incident)
	}
	for _, c := range result.Carried {
		if c.Carrier != announce.CarrierDropped &&
			c.Decision.Action == incident.Announce {
			note(c.Decision.Incident.ID, c.At)
		}
		// A listed incident that resolved is no longer tracked, and the
		// digest that carried it holds no incident of its own.
		final[c.Decision.Incident.ID] = latest(
			final[c.Decision.Incident.ID], c.Decision.Incident)
	}
	for _, p := range result.Incidents {
		if !p.Announced.IsZero() {
			note(p.ID, p.Announced)
		}
	}
	var out []reported
	index := map[string]int{}
	for id, at := range first {
		p := successor(final, final[id])
		tier := max(loudest[id], loudest[p.ID], p.Tier)
		if i, seen := index[p.ID]; seen {
			out[i].Tier = max(out[i].Tier, tier)
			continue
		}
		index[p.ID] = len(out)
		out = append(out, reported{
			ID: p.ID, Root: p.Root.String(), Cause: p.Cause, Tier: tier,
			First: at, Note: lastNote(result, p.ID),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].First.Equal(out[j].First) {
			return out[i].First.Before(out[j].First)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// loudestTiers is the loudest tier each incident had in any decision or
// final state.
func loudestTiers(result replay.Result) map[string]incident.Tier {
	loudest := map[string]incident.Tier{}
	note := func(p incident.Incident) {
		loudest[p.ID] = max(loudest[p.ID], p.Tier)
	}
	for _, p := range result.Incidents {
		note(p)
	}
	for _, d := range result.Decisions {
		note(d.Incident)
	}
	return loudest
}

// latest keeps the tracked final state unless only the decision knows the
// incident.
func latest(tracked, decided incident.Incident) incident.Incident {
	if tracked.ID == "" {
		return decided
	}
	return tracked
}

func successor(
	final map[string]incident.Incident, p incident.Incident,
) incident.Incident {
	for range 8 {
		next, ok := final[p.SupersededBy]
		if p.SupersededBy == "" || !ok {
			return p
		}
		p = next
	}
	return p
}

// auditEntries turns a replay's messages into audit entries, as the
// application logs them, with incident keys prefixed so the entries of
// several replays can be scored together.
func auditEntries(prefix string, result replay.Result) []audit.Entry {
	entries := make([]audit.Entry, 0, len(result.Decisions))
	for i, d := range result.Decisions {
		entry := pipeline.AuditEntry(d, result.Messages[i], result.Times[i])
		if entry.Incident == "" {
			// Summaries and digests are conversations of their own, one
			// per message key, so several digests never count as one
			// incident with many messages.
			entry.Incident = result.Messages[i].Key
			if entry.Incident == "" {
				entry.Incident = "startup-summary"
			}
			entry.Action = audit.ActionCreate
			if d.Reason == "startup summary resolved" ||
				d.Reason == "roll-up resolved" {
				entry.Action = audit.ActionResolved
			}
		}
		entry.Incident = prefix + "/" + entry.Incident
		if entry.Previous != "" {
			entry.Previous = prefix + "/" + entry.Previous
		}
		entries = append(entries, entry)
	}
	return entries
}
