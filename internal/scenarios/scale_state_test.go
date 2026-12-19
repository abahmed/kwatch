package scenarios

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/flight"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/pipeline"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/storage"
)

// scaleState is a real state file beside the replay: the engine's own
// stores (incidents, changes, timeline, baselines, fingerprints) and the
// always-on flight recorder, which the application opens on the same
// file. The state clock is the simulated one.
type scaleState struct {
	t        testing.TB
	store    *storage.Store
	path     string
	recorder *flight.Recorder
	submit   flight.Submit
	log      replay.Log
	fed      int
	// flushes is how long each flight batch took to commit.
	flushes []time.Duration
	clock   time.Time
}

func openScaleState(t testing.TB, log replay.Log) *scaleState {
	t.Helper()
	s := &scaleState{t: t, log: log, clock: log.Start,
		path: filepath.Join(t.TempDir(), "state.db")}
	now := func() time.Time { return s.clock }
	store, err := storage.Open(s.path, storage.Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if _, err := store.Claim(); err != nil {
		t.Fatal(err)
	}
	salt, err := flight.LoadSalt(store)
	if err != nil {
		t.Fatal(err)
	}
	s.recorder, err = flight.NewRecorder(flight.NewRing(store), salt, now)
	if err != nil {
		t.Fatal(err)
	}
	s.store = store
	s.submit = s.recorder.Wrap(func(_ context.Context,
		_ ...inventory.Observation) {
	})
	return s
}

// feed records the log entries up to at, as the sources would have, and
// times the flush the recorder's own timer would make.
func (s *scaleState) feed(at time.Time) {
	s.clock = at
	for s.fed < len(s.log.Entries) && !s.log.Entries[s.fed].At.After(at) {
		s.submit(s.t.Context(), s.log.Entries[s.fed].Observation)
		s.fed++
	}
	began := processCPU()
	s.recorder.Flush()
	s.flushes = append(s.flushes, processCPU()-began)
}

// scaleStateResult is what the state file holds after a run.
type scaleStateResult struct {
	fileMiB, logicalMiB, pinnedMiB float64
	passTime, openTime, copyTime   time.Duration
	afterCopyMiB                   float64
}

// settle runs one compactor pass and measures the file: how long the
// pass took, and how long a start takes to open it and to rewrite it
// when it is far over its cap (the rewrite of shrink.go).
func (s *scaleState) settle() scaleStateResult {
	s.t.Helper()
	var r scaleStateResult
	began := processCPU()
	pass, err := storage.NewCompactor(s.store,
		storage.DefaultPolicy()).Pass(s.t.Context())
	if err != nil {
		s.t.Fatal(err)
	}
	r.passTime = processCPU() - began
	r.fileMiB = toMiB(fileBytes(s.t, s.path))
	r.logicalMiB, r.pinnedMiB = toMiB(pass.Bytes), toMiB(pass.PinnedBytes)
	r.openTime, r.copyTime, r.afterCopyMiB = s.reopen()
	return r
}

func toMiB(n int64) float64 { return float64(n) / (1 << 20) }

func fileBytes(t testing.TB, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// reopen copies the file, opens the copy as a start does, then opens it
// again with a cap an eighth of its size so the open rewrites it.
func (s *scaleState) reopen() (open, rewrite time.Duration, after float64) {
	s.t.Helper()
	data, err := os.ReadFile(s.path)
	if err != nil {
		s.t.Fatal(err)
	}
	copyPath := filepath.Join(s.t.TempDir(), "state.db")
	if err := os.WriteFile(copyPath, data, 0o600); err != nil {
		s.t.Fatal(err)
	}
	opts := storage.Options{Now: func() time.Time { return s.clock }}
	open = s.timedOpen(copyPath, opts)
	opts.SizeCap = int64(len(data)) / 8
	rewrite = s.timedOpen(copyPath, opts)
	return open, rewrite, toMiB(fileBytes(s.t, copyPath))
}

func (s *scaleState) timedOpen(path string, o storage.Options) time.Duration {
	began := time.Now()
	store, err := storage.Open(path, o)
	took := time.Since(began)
	if err != nil {
		s.t.Fatal(err)
	}
	_ = store.Close()
	return took
}

// runScaleState replays profile p with a real state file and returns the
// measurement and the state it left.
func runScaleState(
	t testing.TB, p scaleProfile,
) (*scaleMeasure, *scaleState) {
	t.Helper()
	var state *scaleState
	m := runScaleWith(t, p, func(
		log replay.Log, deps *pipeline.Dependencies,
	) func(time.Time) {
		state = openScaleState(t, log)
		deps.Store = pipeline.NewIncidentStore(state.store)
		return state.feed
	})
	return m, state
}

func (s *scaleState) report(t testing.TB, r scaleStateResult) {
	t.Helper()
	t.Logf("state file %.1f MiB (%.1f MiB of data, %.1f MiB of it "+
		"pinned)", r.fileMiB, r.logicalMiB, r.pinnedMiB)
	t.Logf("flight batch CPU: p50 %s p99 %s max %s (%d batches)",
		ms(percentile(s.flushes, 0.5)), ms(percentile(s.flushes, 0.99)),
		ms(percentile(s.flushes, 1)), len(s.flushes))
	t.Logf("compaction pass %s; open %s; rewrite on open %s (to %.1f MiB)",
		ms(r.passTime), ms(r.openTime), ms(r.copyTime), r.afterCopyMiB)
}

// fillState writes about size bytes of random values of valueBytes each,
// the way the timeline log is written (many small entries, 2,048 to a
// transaction), and closes the store. Random bytes do not compress, as
// the flight recorder's gzip batches do not.
func fillState(t testing.TB, path string, size, valueBytes int) {
	t.Helper()
	at := scaleStart
	store, err := storage.Open(path, storage.Options{
		Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Claim(); err != nil {
		t.Fatal(err)
	}
	log := storage.TimelineLog[[]byte](store)
	rng := rand.New(rand.NewPCG(1, 2))
	per := valueBytes * 4 / 3 // base64 of the JSON encoding
	for written := 0; written < size; {
		batch := make([]storage.Entry[[]byte], 0, 2048)
		for len(batch) < cap(batch) && written < size {
			value := make([]byte, valueBytes)
			for i := range value {
				value[i] = byte(rng.Uint32())
			}
			at = at.Add(time.Millisecond)
			batch = append(batch, storage.Entry[[]byte]{
				Entity: fmt.Sprintf("pod/ns-%d/p-%d", len(batch)%50,
					written), At: at, Value: value})
			written += per
		}
		if err := log.AppendAll(batch); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
}

// rewriteTimes opens the file as a start does, then again with a cap
// that makes the open rewrite all of it, and reports both.
func rewriteTimes(
	t testing.TB, path string, size int,
) (open, rewrite time.Duration) {
	t.Helper()
	s := &scaleState{t: t, clock: scaleStart.Add(48 * time.Hour)}
	opts := storage.Options{Now: func() time.Time { return s.clock }}
	open = s.timedOpen(path, opts)
	opts.SizeCap = int64(size) * 3 / 4
	return open, s.timedOpen(path, opts)
}
