package scenarios

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/pipeline"
	"github.com/abahmed/kwatch/internal/pipeline/announce"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/storage"
)

// A restored run is two sessions of kwatch sharing one state file. The
// first replays the log up to the cut and stops the way a pod does on
// SIGTERM: the engine's final save goes through the real incident store
// (pipeline.NewIncidentStore) into a real state file (storage.Open), so
// incident records, fingerprints, the startup marker, the change
// history, the timeline and every other part the engine persists take
// the production encoding. The second session opens that file again,
// claims it and builds a new engine, which restores at start exactly as
// the application's does: restore grace, model settle and the restored
// listing are the engine's own. Its log is what informers deliver after
// a restart (restoreRelist), then the rest of the original log; the
// sources count as synced once that list is in.
//
// Where this differs from production:
//   - kwatch is down for no time at all, so nothing changes in between
//     and no gap is reported (the application reports gaps of five
//     minutes or more); the restart history says it was a rollout.
//   - the first session writes a real state file where the
//     uninterrupted replay keeps an in-memory store; the comparison
//     checks that both told people the same before the cut.
//   - the Investigator is left out of both runs (see newDependencies).

// restoreReason is the stop reason the second session is told, as the
// application reads it from its restart history: a rollout of kwatch.
const restoreReason = "deployment_rollout"

// storeClockStep is how often the state file's clock follows the
// simulated time. The file reads its clock only for record expiry,
// retention and the fingerprint write interval, all minutes or more.
const storeClockStep = 10 * time.Second

// restoreCut is one restart: the time kwatch stops and starts again,
// and the index of the first entry the second session receives.
type restoreCut struct {
	name  string
	at    time.Time
	index int
}

// restoredRun is what the two sessions told people, in order, and what
// the second one tracked when the replay ended.
type restoredRun struct {
	first, second replay.Result
}

// storeClock is the state file's clock: the simulated time, set by the
// replay's tick hook and read by the store's writer goroutines.
type storeClock struct{ nanos atomic.Int64 }

func newStoreClock(at time.Time) *storeClock {
	c := &storeClock{}
	c.set(at)
	return c
}

func (c *storeClock) set(at time.Time) { c.nanos.Store(at.UnixNano()) }

func (c *storeClock) now() time.Time {
	return time.Unix(0, c.nanos.Load()).UTC()
}

// session is one run of kwatch against the shared state file.
type session struct {
	log  replay.Log
	opts replay.Options
	// warm seeds the marker of a startup summary already sent, as the
	// in-memory store of the uninterrupted run reports it.
	warm bool
	// restarted marks the session that follows the restart.
	restarted bool
}

// runRestored replays log with a restart at cut. full is the
// uninterrupted replay of the same log, whose end the second session
// keeps.
func runRestored(
	t *testing.T, log replay.Log, e expectation, cut restoreCut,
	full replay.Result,
) restoredRun {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.db")
	opts := e.options(log.Start)
	first := session{
		log:  replay.Log{Start: log.Start, Entries: log.Entries[:cut.index]},
		warm: opts.SyncAt.IsZero(),
	}
	first.opts = sessionOptions(first.log, cut.at)
	first.opts.SyncAt = opts.SyncAt
	second := session{
		log: replay.Log{
			Start: cut.at,
			Entries: append(restoreRelist(log.Entries[:cut.index], cut.at),
				log.Entries[cut.index:]...),
		},
		restarted: true,
	}
	second.opts = sessionOptions(second.log, full.End)
	second.opts.SyncAt = cut.at
	return restoredRun{
		first:  runSession(t, path, e, first),
		second: runSession(t, path, e, second),
	}
}

// sessionOptions are replay options that end the session at end.
func sessionOptions(log replay.Log, end time.Time) replay.Options {
	last := log.Start
	if n := len(log.Entries); n > 0 {
		last = log.Entries[n-1].At
	}
	return replay.Options{Tail: end.Sub(last)}
}

// runSession replays one session against the state file at path, then
// closes the file as the application does when it stops.
func runSession(
	t *testing.T, path string, e expectation, s session,
) replay.Result {
	t.Helper()
	clock := newStoreClock(s.log.Start)
	file, err := storage.Open(path, storage.Options{Now: clock.now})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := file.Claim(); err != nil {
		t.Fatal(err)
	}
	store := pipeline.NewIncidentStore(file)
	if s.warm {
		err := store.SaveStartup(announce.StartupState{Complete: true})
		if err != nil {
			t.Fatal(err)
		}
	}
	deps := newDependencies(e.hiddenKinds()...)
	deps.Store = store
	if s.restarted {
		deps.Restart = announce.Restart{At: s.log.Start,
			Reason: restoreReason}
	}
	opts := s.opts
	opts.Tick, opts.Every = clock.set, storeClockStep
	result, err := replay.Run(context.Background(), s.log, deps, opts)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
