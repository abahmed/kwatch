package app

import (
	"context"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/kubeclient"
)

// heapSampleEvery is how often the heap is sampled.
const heapSampleEvery = 15 * time.Second

const heapPressureReason = "HeapPressure"

// optionalWatches is the source as heap pressure sees it.
type optionalWatches interface {
	Shed() []string
	Resume() []string
	ShedKinds() []string
}

// heapSink is the health server as heap pressure reports to it.
type heapSink interface {
	sourceStatusSink
	SetHeapShed(kinds []string)
}

// heapPressure stops the optional watches while the heap is near the
// memory limit and starts them again once it is well below, keeping
// pods, nodes, events and workloads running throughout.
type heapPressure struct {
	source optionalWatches
	guard  heapGuard
	heap   func() int64
	limit  func() int64
	sink   heapSink
	event  func(ctx context.Context, kinds []string)
}

// sample takes one reading and acts on it.
func (h *heapPressure) sample(ctx context.Context) {
	switch h.guard.observe(h.heap(), h.limit()) {
	case heapShed:
		h.shed(ctx)
	case heapResume:
		h.resume()
	}
}

func (h *heapPressure) shed(ctx context.Context) {
	kinds := h.source.Shed()
	// Give the stopped informers' memory back now: the next sample
	// then reads what is left, not what is waiting to be collected.
	debug.FreeOSMemory()
	if len(kinds) == 0 {
		return
	}
	if h.sink != nil {
		h.sink.SetHeapShed(h.source.ShedKinds())
		h.sink.SetComponentStatus(health.HeapPressureComponent,
			"degraded", "heap_pressure", false)
	}
	if h.event != nil {
		h.event(ctx, kinds)
	}
}

func (h *heapPressure) resume() {
	h.source.Resume()
	if h.sink == nil {
		return
	}
	h.sink.SetHeapShed(nil)
	h.sink.SetComponentStatus(health.HeapPressureComponent,
		"running", "", true)
}

// run samples until ctx ends.
func (h *heapPressure) run(ctx context.Context, tick <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			h.sample(ctx)
		}
	}
}

// liveHeap is the bytes the Go heap holds in objects, garbage not yet
// collected included.
func liveHeap() int64 {
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return int64(s[0].Value.Uint64())
}

// heapPressureRunner builds the runner that sheds the optional kinds of
// source under heap pressure. The limit is GOMEMLIMIT when set below the
// container's, else the container's cgroup limit.
func (p *pipelineBuild) heapPressureRunner(
	source optionalWatches,
) func(context.Context) {
	reader := health.NewUsageReader(health.CgroupRoot, "",
		p.deps.clients.Clock.Now)
	h := &heapPressure{
		source: source, heap: liveHeap,
		limit: func() int64 {
			u := reader.Use()
			return health.MemoryBase(u.GoLimit, u.MemoryLimit)
		},
		event: p.heapShedEvent,
	}
	if hs := p.deps.healthServer; hs != nil {
		h.sink = hs
	}
	return func(ctx context.Context) {
		tick := time.NewTicker(heapSampleEvery)
		defer tick.Stop()
		h.run(ctx, tick.C)
	}
}

// heapShedEvent records one Warning Event in kwatch's own namespace.
func (p *pipelineBuild) heapShedEvent(ctx context.Context, kinds []string) {
	client := p.deps.clients.Kubernetes
	name := incident.OwnWorkloadOf(os.Getenv("POD_NAME"))
	if client == nil || name == "" {
		return
	}
	emitOwnWarning(ctx, client, kubeclient.GetNamespace(), name,
		clock.Require(p.clock), heapPressureReason, heapShedMessage(kinds))
}

func heapShedMessage(kinds []string) string {
	return "kwatch is near its memory limit and stopped watching " +
		"optional kinds (" + strings.Join(kinds, ", ") + "); pods, " +
		"nodes, events and workloads are still watched"
}
