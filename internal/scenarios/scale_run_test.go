package scenarios

import (
	"context"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/pipeline"
	"github.com/abahmed/kwatch/internal/replay"
)

var scaleStart = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

// scaleTail is how long the replay runs after the last churn, so the
// planted failures settle into incidents.
const scaleTail = 10 * time.Minute

// scaleMeasure is what one replay of a scale profile measured.
type scaleMeasure struct {
	profile scaleProfile
	gen     scaleLog
	// listLooks and churnLooks are the CPU time of each look: one
	// interval of the initial list, and one of the busy period.
	listLooks, churnLooks []time.Duration
	// heap is the live heap after a collection, minus what the
	// generated log itself holds; inuse is HeapInuse the same way.
	heapMiB, inuseMiB float64
	// mallocs is the allocations the engine made per observation of the
	// busy period.
	mallocs, bytes float64
	model          inventory.Stats
	incidents      []incident.Incident
	decisions      int
}

// memSample is the heap after two collections.
func memSample() runtime.MemStats {
	runtime.GC()
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats
}

// tracker follows one replay from its ticks.
type tracker struct {
	m       *scaleMeasure
	model   *inventory.Model
	base    runtime.MemStats
	first   runtime.MemStats
	lastCPU time.Duration
	marked  bool
	// every is how often the heap is sampled.
	every  time.Duration
	nextAt time.Time
	extra  func(time.Time)
}

// tick runs at every look boundary with the engine idle. The CPU time
// since the previous tick is that look's cost.
func (k *tracker) tick(at time.Time) {
	used := processCPU() - k.lastCPU
	if !at.After(k.m.gen.syncAt) {
		k.m.listLooks = append(k.m.listLooks, used)
	} else {
		k.m.churnLooks = append(k.m.churnLooks, used)
		k.markChurn()
	}
	k.maintain(at)
	if k.extra != nil {
		k.extra(at)
	}
	k.lastCPU = processCPU()
}

// markChurn remembers the allocation counters at the first busy look.
func (k *tracker) markChurn() {
	if k.marked {
		return
	}
	k.marked = true
	runtime.ReadMemStats(&k.first)
}

// maintain prunes the model as the application does and samples the
// heap now and then.
func (k *tracker) maintain(at time.Time) {
	if at.Before(k.nextAt) {
		return
	}
	k.nextAt = at.Add(k.every)
	k.model.PruneKeeping(at.Add(-2*time.Hour),
		at.Add(-inventory.ChangeRetention))
	now := memSample()
	k.m.heapMiB = delta(now.HeapAlloc, k.base.HeapAlloc)
	k.m.inuseMiB = delta(now.HeapInuse, k.base.HeapInuse)
}

func delta(now, base uint64) float64 {
	return float64(int64(now)-int64(base)) / (1 << 20)
}

// scaleSetup adjusts the dependencies of a run and returns a function
// to call at every look, or nil.
type scaleSetup func(replay.Log, *pipeline.Dependencies) func(time.Time)

// runScale generates profile p and replays it through the engine with
// the application's detectors and solver, and measures the run.
func runScale(t testing.TB, p scaleProfile) *scaleMeasure {
	t.Helper()
	return runScaleWith(t, p, nil)
}

// runScaleWith is runScale with setup applied to the dependencies.
func runScaleWith(
	t testing.TB, p scaleProfile, setup scaleSetup,
) *scaleMeasure {
	t.Helper()
	began := processCPU()
	m := &scaleMeasure{profile: p, gen: generateScale(p, scaleStart)}
	t.Logf("generated %d entries in %v CPU", len(m.gen.log.Entries),
		processCPU()-began)
	opts := replay.Options{
		SyncAt: m.gen.syncAt, Tail: scaleTail, Every: p.look,
		Discard: true,
	}
	deps := withSync(newDependencies(), opts)
	deps.Sink = func(_ context.Context, _ incident.Decision,
		_ notification.Message) {
		m.decisions++
	}
	k := &tracker{m: m, model: deps.Model, every: 5 * time.Minute}
	if setup != nil {
		k.extra = setup(m.gen.log, &deps)
	}
	opts.Tick = k.tick
	k.base = memSample()
	k.lastCPU = processCPU()
	result, err := replay.Run(t.Context(), m.gen.log, deps, opts)
	if err != nil {
		t.Fatal(err)
	}
	m.finish(k, result)
	runtime.KeepAlive(deps)
	return m
}

// finish records the allocation totals and the outcome of the replay.
func (m *scaleMeasure) finish(k *tracker, result replay.Result) {
	var end runtime.MemStats
	runtime.ReadMemStats(&end)
	n := float64(m.gen.churn)
	m.mallocs = float64(end.Mallocs-k.first.Mallocs) / n
	m.bytes = float64(end.TotalAlloc-k.first.TotalAlloc) / n
	m.model, m.incidents = k.model.Stats(), result.Incidents
}

// percentile is the p-th percentile (0..1) of durations.
func percentile(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	sorted := slices.Clone(d)
	slices.Sort(sorted)
	return sorted[min(int(float64(len(sorted))*p), len(sorted)-1)]
}
