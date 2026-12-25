package pipeline

import (
	"errors"
	"sync/atomic"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/pipeline/announce"
)

// persistence owns everything the engine keeps in its store. Two writers
// do the I/O, each on its own goroutine: the incident writer saves
// incident records, fingerprints and the startup marker, and the history
// writer saves the timeline and the baselines. The decision loop only
// hands them snapshots and never waits for a write, except for the
// record of an announcement about to be handed to delivery
// (handoff_save.go).
//
// It also keeps the fingerprints read at start, until the initial list
// has been compared with them to find changes made while kwatch was down.
type persistence struct {
	// incidents writes the IncidentStore; nil without a Store.
	incidents *storeWriter
	// history feeds health marks, baselines and the timeline.
	history *historyRecorder
	// openOnly marks a baseline (Community) start. It still saves, and
	// restores, the incidents that were announced and are open, so their
	// resolves are sent after a restart and a pager alert is not left
	// open for good. Fingerprints, the startup marker and every other
	// part of the earlier run stay unsaved: those are Pro.
	openOnly bool
	// saved holds fingerprints from the previous run until reconciled is
	// set. Fingerprint snapshots are not written before, so a restart in
	// between still compares against the previous run.
	saved      map[string]string
	reconciled bool
	// started is set once the incident writer's goroutine runs. Run
	// returns before it when restore fails; a writer that never ran
	// counts as stopped, so the caller may close the store.
	started atomic.Bool
	// fingerprinted is when the last fingerprint snapshot was built,
	// clocked the last detection clocks (clocks.go); clocksRestored says
	// this run restored clocks. waiting are the run's rechecks: an
	// entity in them is counting down a wait (clocks.go).
	fingerprinted  time.Time
	clocked        time.Time
	clocksRestored bool
	waiting        *rechecks
	// carried are the saved fingerprints of kinds that had not synced
	// when they were compared (see carriedKinds).
	carried carriedKinds
	// unread are the kinds whose missed changes were not read back yet
	// (applyEdits). It is empty before the sources sync.
	unread []missedKind
	// last are the incident records last handed to the writer, or
	// restored: what the store holds or is about to (handoff_save.go).
	// Only the loop reads and replaces it; the writer may still read
	// the slice, so it is never changed in place.
	last []incident.Record
}

func newPersistence(deps Dependencies, stats *workerStats) *persistence {
	p := &persistence{history: newHistoryRecorder(deps, stats)}
	if deps.Store != nil {
		p.incidents = newStoreWriter(deps.Store, deps.Timer, stats)
		p.openOnly = deps.baselineStart()
	}
	return p
}

// fingerprintsDue reports whether the store would write a fingerprint
// snapshot built at now (see fingerprintInterval).
func (p *persistence) fingerprintsDue(now time.Time) bool {
	return p.fingerprinted.IsZero() ||
		now.Sub(p.fingerprinted) >= fingerprintInterval
}

// startIncidentWriter starts the incident writer's goroutine.
func (p *persistence) startIncidentWriter() {
	if p.incidents != nil {
		p.started.Store(true)
		go p.incidents.run()
	}
}

// saveStartup hands the startup marker to the incident writer. A failed
// write is retried with the next batch; the worst case is one more
// startup summary.
func (p *persistence) saveStartup(state announce.StartupState) {
	if p.incidents == nil || p.openOnly {
		return
	}
	// The writer reads the marker on its own goroutine: hand it copies
	// the loop never appends to.
	state = state.Clone()
	p.incidents.offer(storeSnapshot{startup: &state})
}

// fenced reports that a newer leader claimed the store, so this process
// is deposed and its writer dropped its state for good.
func (p *persistence) fenced() bool {
	return p.incidents != nil && p.incidents.isFenced()
}

// askStop asks both writers for their final write without waiting, so
// the two writes run at the same time.
func (p *persistence) askStop() {
	if p.incidents != nil {
		p.incidents.askStop()
	}
	p.history.askStop()
}

// stopped reports whether both writers have returned, or never ran.
func (p *persistence) stopped() bool {
	if p.history != nil && !p.history.stopped() {
		return false
	}
	if p.incidents == nil || !p.started.Load() {
		return true
	}
	select {
	case <-p.incidents.done:
		return true
	default:
		return false
	}
}

// ErrFenced is what Run returns once a newer leader claimed the store:
// this process no longer owns the state and must not send anything.
var ErrFenced = errors.New("pipeline: store claimed by a newer leader")
