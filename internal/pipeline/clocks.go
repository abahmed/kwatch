package pipeline

import (
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/storage"
)

// The detection clocks are when each bad state began, as detectors and
// the model count it: the detectors' onsets and tracked values, and the
// Since, Flips and FirstSeen of the attributes of the entities that are
// failing, waited out or recently changed, and of what backs a failing
// Service. Without them a restart
// starts every waiting period again, so a finding due before the
// restart rises only a full wait after it. They are saved with the
// fingerprints, as one value of the state bucket, and restored at start
// unless kwatch was down for longer than maxClockGap: a state may have
// ended and begun again while nobody watched.

// clockState is the saved detection clocks. Started is the run's floor
// of findings stamped at observation time (Engine.started), which the
// restored clocks carry.
type clockState struct {
	V        int
	SavedAt  time.Time
	Started  time.Time               `json:",omitzero"`
	Onsets   []detection.OnsetClock  `json:",omitempty"`
	Entities []inventory.EntityClock `json:",omitempty"`
	// Rechecks are the pending rechecks (clocks_rechecks.go).
	Rechecks []recheckClock `json:",omitempty"`
	// Created are the recent creations the change history does not
	// persist (clocks_created.go).
	Created []inventory.Change `json:",omitempty"`
}

// clockVersion is the version of clockState; another one is ignored.
const clockVersion = 1

// maxClockGap is how long kwatch may be down for its clocks to be
// restored: the shortest downtime the application reports as a gap. A
// longer one starts the clocks again, as without them.
const maxClockGap = 5 * time.Minute

// clockRecent is how far back an attribute change makes an entity's
// clocks worth saving, besides failing and waited-out entities.
const clockRecent = time.Hour

// clockStore is the part of a store that keeps the clocks.
type clockStore interface {
	SaveClocks(clockState) error
	// LoadClocks reports false when none were saved.
	LoadClocks() (clockState, bool, error)
}

var _ clockStore = (*diskIncidents)(nil)

// clocksKey holds the clocks in the state bucket.
const clocksKey = "pipeline.clocks"

// SaveClocks implements clockStore.
func (d *diskIncidents) SaveClocks(state clockState) error {
	return storage.StateValues[clockState](d.store).Put(clocksKey, state)
}

// LoadClocks implements clockStore.
func (d *diskIncidents) LoadClocks() (clockState, bool, error) {
	return storage.StateValues[clockState](d.store).Get(clocksKey)
}

// failingFamily lists the owners of each failing entity's pod, and what
// those own besides pods: the ReplicaSets and ControllerRevisions whose
// first sighting tells a version that predates a release from the newest
// (explain's previousFails). Without their FirstSeen every version looks
// first seen at the restart, after any release, and the release is
// blamed though an earlier version fails too.
func (e *Engine) failingFamily() []inventory.EntityID {
	model := e.deps.Model
	seen := map[inventory.EntityID]bool{}
	var out []inventory.EntityID
	for id, findings := range e.findings {
		if !failsOnItsOwn(findings) {
			continue
		}
		if pod, ok := rootcause.PodOf(model, id); ok {
			id = pod
		}
		for _, owner := range rootcause.OwnerChain(model, id) {
			if !seen[owner] {
				seen[owner] = true
				out = append(out, ownerAndVersions(model, owner)...)
			}
		}
	}
	return out
}

// ownerAndVersions is owner and what it owns besides pods.
func ownerAndVersions(
	model inventory.Reader, owner inventory.EntityID,
) []inventory.EntityID {
	out := []inventory.EntityID{owner}
	for _, child := range model.Related(owner, inventory.OwnedBy,
		inventory.Incoming) {
		if child.Kind != kube.KindPod {
			out = append(out, child)
		}
	}
	return out
}

// backers lists what provides the endpoints of each Service in ids: the
// EndpointSlices whose ready count says since when it is empty, which
// explain compares with when the failures beside it began. Without
// their clocks the restart's list dates every emptiness at the restart,
// after failures it came before.
func backers(
	model inventory.Reader, ids []inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, id := range ids {
		if id.Kind == kube.KindService {
			out = append(out, model.Related(id, inventory.Backs,
				inventory.Incoming)...)
		}
	}
	return out
}

// failsOnItsOwn reports a finding that is not a configuration risk.
func failsOnItsOwn(findings []detection.Finding) bool {
	for _, f := range findings {
		if !f.Advisory {
			return true
		}
	}
	return false
}

// newRechecks makes the run's rechecks, which the clocks read, with
// the ones the clocks restored.
func (s *persistence) newRechecks() *rechecks {
	s.waiting = newRechecks()
	s.waiting.seed(s.restoredRechecks)
	s.restoredRechecks = nil
	return s.waiting
}

// exportClocks is the clocks to save at now: every onset, and the
// clocks of the entities with an onset, a finding, a recent change or
// a wait still counting down. A wait counted from an attribute's Since
// (a claim Pending since it was created, say) has no onset; without
// its entity's clocks it starts over at the restart.
func (e *Engine) exportClocks(now time.Time) *clockState {
	onsets := e.deps.Detectors.ExportOnsets()
	ids := make([]inventory.EntityID, 0, len(onsets)+len(e.findings))
	for _, o := range onsets {
		ids = append(ids, o.Entity)
	}
	for id := range e.findings {
		ids = append(ids, id)
	}
	if w := e.storage.waiting; w != nil {
		for id := range w.index {
			ids = append(ids, id)
		}
	}
	ids = append(ids, e.failingFamily()...)
	ids = append(ids, backers(e.deps.Model, ids)...)
	return &clockState{V: clockVersion, SavedAt: now, Started: e.started,
		Onsets:   onsets,
		Entities: e.deps.Model.ExportClocks(ids, now.Add(-clockRecent)),
		Rechecks: e.storage.waiting.export(),
		Created:  recentCreations(e.deps.Model, now.Add(-clockRecent))}
}

// clocksDue is the clocks to save at now, or nil: once per
// fingerprintInterval and on the final save (force). A run that
// restored clocks saves none before the sources synced, as its model
// still waits for some of them; the saved ones stay.
func (e *Engine) clocksDue(now time.Time, force bool) *clockState {
	s := e.storage
	if s.clocksRestored && !s.reconciled {
		return nil
	}
	if !force && !s.clocked.IsZero() && now.Sub(s.clocked) <
		fingerprintInterval {
		return nil
	}
	s.clocked = now
	return e.exportClocks(now)
}

// restoreClocks puts the saved clocks back at start, before the sources
// report, unless they are of another version, from the future, or older
// than maxClockGap.
func (e *Engine) restoreClocks(now time.Time) {
	store, ok := e.deps.Store.(clockStore)
	if !ok {
		return
	}
	state, found, err := store.LoadClocks()
	if err != nil || !found || state.V != clockVersion {
		if err != nil {
			klog.ErrorS(err, "pipeline: restore detection clocks; "+
				"starting them again", "component", "pipeline",
				"operation", "restore")
		}
		return
	}
	gap := now.Sub(state.SavedAt)
	if gap < 0 || gap > maxClockGap {
		klog.InfoS("detection clocks not restored", "component",
			"pipeline", "operation", "restore", "gap", gap.String())
		return
	}
	e.storage.clocksRestored = true
	e.storage.restoredRechecks = state.Rechecks
	e.storage.history.savedCreations = state.Created
	onsets := e.deps.Detectors.RestoreOnsets(state.Onsets)
	e.deps.Incidents.RestoredStarts(state.SavedAt)
	entities := e.deps.Model.RestoreClocks(state.Entities,
		now.Add(restoreGrace))
	if !state.Started.IsZero() && state.Started.Before(e.started) {
		e.started = state.Started
		e.deps.Incidents.ContinueFrom(state.Started)
	}
	klog.InfoS("restored detection clocks", "component", "pipeline",
		"operation", "restore", "onsets", onsets, "entities", entities,
		"gap", gap.String())
}
