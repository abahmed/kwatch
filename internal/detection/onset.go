package detection

import (
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// onsets remembers, per entity, when each ongoing bad state began. A
// detector's waiting period must run from the start of the bad state:
// the attribute it reads changes with every new value (one more replica
// lost, a few milliseconds more latency), so the attribute's own Since
// would restart the wait on every change.
//
// A state is kept only while a detector keeps asking for it: after each
// evaluation of an entity, the states nobody asked for are forgotten.
// An entity that is gone is evaluated without detectors, so its states
// are forgotten too.
type onsets struct {
	mu       sync.Mutex
	byEntity map[inventory.EntityID]map[string]onsetEntry
}

// onsetEntry is one remembered state and the detector that asked for it
// last, so an evaluation that could not run that detector keeps only its
// states.
type onsetEntry struct {
	at    time.Time
	owner string
	// tracked marks a value kept by Track: a reading, not a bad state.
	tracked bool
	// kept marks the start of a raised finding (KeptSince): no wait.
	kept bool
	// settled marks the state of a standing risk (settle).
	settled bool
	// seen is the entity's first sighting when the state was asked for,
	// and restored marks a state put back after a restart (see
	// sameObject).
	seen     time.Time
	restored bool
}

func newOnsets() *onsets {
	return &onsets{byEntity: map[inventory.EntityID]map[string]onsetEntry{}}
}

// begin starts one evaluation of id, first seen at firstSeen (zero when
// absent): it returns the states known so far.
func (o *onsets) begin(
	id inventory.EntityID, firstSeen time.Time,
) *onsetScope {
	o.mu.Lock()
	defer o.mu.Unlock()
	return &onsetScope{known: ofObject(o.byEntity[id], firstSeen),
		kept: map[string]onsetEntry{}, firstSeen: firstSeen}
}

// ofObject is known without the restored states of another object than
// the one first seen at firstSeen. known itself is not changed: another
// evaluation may read it.
func ofObject(
	known map[string]onsetEntry, firstSeen time.Time,
) map[string]onsetEntry {
	var out map[string]onsetEntry
	for key, entry := range known {
		if entry.sameObject(firstSeen) {
			continue
		}
		if out == nil {
			out = maps.Clone(known)
		}
		delete(out, key)
	}
	if out == nil {
		return known
	}
	return out
}

// sameObject reports whether a restored state was counted on the object
// first seen at firstSeen. The model puts back an entity's first
// sighting after a restart only for the same object (its UID, or its
// pod's for a container), so another one is an object created again
// under the name while kwatch was down: its state begins anew. A state
// saved without a first sighting, or an absent entity, passes.
func (e onsetEntry) sameObject(firstSeen time.Time) bool {
	return !e.restored || e.seen.IsZero() || firstSeen.IsZero() ||
		e.seen.Equal(firstSeen)
}

// finish keeps only the states the evaluation asked for. The states of a
// detector that could not run fully (it panicked, needed a kind not
// synced or found a source stale) stay too: it could not ask for them,
// and forgetting them would restart its waiting period. Every other
// detector's unasked states are forgotten as usual. An evaluation that
// did not finish (done false) keeps every state.
func (o *onsets) finish(
	id inventory.EntityID, scope *onsetScope, unsure []string, done bool,
) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for key, entry := range scope.known {
		if _, asked := scope.kept[key]; asked {
			continue
		}
		if !done || slices.Contains(unsure, entry.owner) {
			scope.kept[key] = entry
		}
	}
	if len(scope.kept) == 0 {
		delete(o.byEntity, id)
		return
	}
	o.byEntity[id] = scope.kept
}

// onsetScope is the onset state of one evaluation of one entity. detector
// names the detector running now, the owner of the states it asks for;
// firstSeen is the entity's first sighting.
type onsetScope struct {
	known     map[string]onsetEntry
	kept      map[string]onsetEntry
	detector  string
	firstSeen time.Time
}

// running names the detector whose states the next asks belong to.
func (s *onsetScope) running(detector string) {
	if s != nil {
		s.detector = detector
	}
}

func (s *onsetScope) ask(key string, at time.Time) {
	s.kept[key] = onsetEntry{at: at, owner: s.detector, seen: s.firstSeen}
}

// restoredStart reports a start of a raised finding under key that a
// restart put back and no look of this run asked for yet.
func (s *onsetScope) restoredStart(key string) bool {
	if s == nil {
		return false
	}
	entry, ok := s.known[key]
	return ok && entry.kept && entry.restored
}

// keep keeps the start of a raised finding under key.
func (s *onsetScope) keep(key string, at time.Time) {
	s.kept[key] = onsetEntry{at: at, owner: s.detector, kept: true,
		seen: s.firstSeen}
}

// track keeps a tracked value under key.
func (s *onsetScope) track(key string, at time.Time) {
	s.kept[key] = onsetEntry{at: at, owner: s.detector, tracked: true,
		seen: s.firstSeen}
}

// watching reports whether a bad state of id is remembered: a detector
// asked for its onset at the last evaluation.
func (o *onsets) watching(id inventory.EntityID) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, entry := range o.byEntity[id] {
		if !entry.tracked && !entry.settled && !entry.kept {
			return true
		}
	}
	return false
}

// settle marks what detector asked for as no wait when all it found is
// Advisory and it asked for no later look: a configuration risk stands
// on a healthy object for good, so it says nothing is on its way.
func (s *onsetScope) settle(
	detector string, found []Finding, waits bool,
) {
	if s == nil || waits || len(found) == 0 {
		return
	}
	for _, f := range found {
		if !f.Advisory {
			return
		}
	}
	for key, entry := range s.kept {
		if entry.owner == detector {
			entry.settled = true
			s.kept[key] = entry
		}
	}
}

// Onset returns when the bad state named key of the evaluated entity
// began. Call it only while the state holds. The first call for a state
// returns firstSeen (or now when firstSeen is zero); later evaluations
// return that same time until an evaluation no longer asks for the
// state. Without a registry, as in detector unit tests, it returns
// firstSeen.
func (c Context) Onset(key string, firstSeen time.Time) time.Time {
	if firstSeen.IsZero() {
		firstSeen = c.Now
	}
	if c.onsets == nil {
		return firstSeen
	}
	at := firstSeen
	if entry, ok := c.onsets.known[key]; ok {
		at = entry.at
	}
	c.onsets.ask(key, at)
	return at
}

// Track records value under key for the evaluated entity and returns the
// value the previous evaluation recorded, false when there was none. It
// lets a detector compare what it reads now with what it read before. Like
// an onset, a tracked value is kept only while every evaluation keeps
// asking for it, and without a registry nothing is remembered. Keep keys
// of tracked values apart from those of onsets.
func (c Context) Track(
	key string, value time.Time,
) (previous time.Time, found bool) {
	if c.onsets == nil {
		return time.Time{}, false
	}
	entry, found := c.onsets.known[key]
	c.onsets.track(key, value)
	return entry.at, found
}

// KeptSince returns when the raised finding named key of the evaluated
// entity began: since on the first call, and that same time on later
// evaluations until one no longer asks for it. The tracker keeps a
// finding's start in the same way while the finding stays raised; this
// start is also saved and restored with the onsets, so a finding read
// from data that a restart reads again (an event listed again begins
// at its last sighting) keeps the start it had. It is no wait: Watching
// leaves it out, and the export gives it a budget of its own. Keep its
// keys apart from those of onsets and tracked values. Without a
// registry it returns since.
func (c Context) KeptSince(key string, since time.Time) time.Time {
	if c.onsets == nil {
		return since
	}
	if entry, ok := c.onsets.known[key]; ok {
		since = entry.at
	}
	c.onsets.keep(key, since)
	return since
}

// HoldRestored keeps, untouched, the starts restored after a restart
// under keys that begin with prefix (KeptSince) that no evaluation has
// asked for yet. A detector calls it while the data its findings are
// read from is not all listed again: a finding not raised yet must not
// lose the start it had before the restart.
func (c Context) HoldRestored(prefix string) {
	if c.onsets == nil {
		return
	}
	for key, entry := range c.onsets.known {
		if _, asked := c.onsets.kept[key]; asked || !entry.restored ||
			!entry.kept || !strings.HasPrefix(key, prefix) {
			continue
		}
		c.onsets.kept[key] = entry
	}
}

// Ongoing reports whether the previous evaluation of the entity asked
// for the state named key, that is, whether the state held then. It does
// not keep the state; call Onset for that. Detectors use it for
// hysteresis: a level crossed stays crossed until the value falls
// clearly below it. Without a registry it reports false.
func (c Context) Ongoing(key string) bool {
	if c.onsets == nil {
		return false
	}
	_, ok := c.onsets.known[key]
	return ok
}
