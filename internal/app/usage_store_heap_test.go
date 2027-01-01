package app

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// usageHeapContainers is a large cluster's container count: half the
// usage history cap.
const usageHeapContainers = 20000

// usageSaveHeapMiB bounds the live heap one save of the usage history
// adds on top of the records it saves. Written in one transaction, a
// save of usageHeapContainers held about 120 MiB, and about 30 MiB at
// the earlier cap of 5,000 records. Measured at 10 to 14 MiB: the
// store's page buffers and when the collector runs vary.
const usageSaveHeapMiB = 24

// A save of a large usage history holds a bounded amount of memory, on
// the first save (every record new) as on a save where every record
// changed (a new clock hour).
func TestUsageSaveHoldsBoundedHeap(t *testing.T) {
	store := newUsageStore(openTestStore(t))
	records := fullDayRecords(usageHeapContainers, 0)
	first := peakLiveDuring(func() {
		require.NoError(t, store.SaveUsage(records))
	})
	records = fullDayRecords(usageHeapContainers, 1)
	changed := peakLiveDuring(func() {
		require.NoError(t, store.SaveUsage(records))
	})
	t.Logf("first save %.1f MiB, all changed %.1f MiB",
		mib(first), mib(changed))
	assert.Less(t, mib(first), float64(usageSaveHeapMiB))
	assert.Less(t, mib(changed), float64(usageSaveHeapMiB))

	got, err := store.LoadUsage()
	require.NoError(t, err)
	assert.Len(t, got, usageHeapContainers, "every record stored")
}

// fullDayRecords returns n records of a full day each, about 2.5 KiB
// encoded, which differ from those of another shift.
func fullDayRecords(
	n, shift int,
) map[inventory.EntityID]kube.UsageRecord {
	out := make(map[inventory.EntityID]kube.UsageRecord, n)
	day := usageNow.Add(-23 * time.Hour)
	for i := range n {
		id := kube.ContainerID("team-a",
			fmt.Sprintf("service-a-5d8f7c9b4-%05d", i), "app")
		run := &kube.UsageRun{Samples: 280 + shift, FirstAt: day,
			LastAt: usageNow, First: 123456789, Peak: 223456789,
			Last: 193456789}
		r := kube.UsageRecord{Node: "node-a", Seen: usageNow,
			UID: fmt.Sprintf("uid-%05d", i), Started: day,
			Run: run, Prev: run, Earlier: run}
		for h := range 23 {
			r.Hours = append(r.Hours, kube.UsageHour{
				Start:       day.Add(time.Duration(h) * time.Hour),
				MemoryBytes: float64(123456789 + h*4099 + shift),
				CPUMilli:    12.345 + float64(h),
			})
		}
		out[id] = r
	}
	return out
}

// peakLiveDuring runs fn and returns the most live heap seen above the
// live heap before it. The collector runs after every percent of
// growth meanwhile, so the live heap it reports follows what fn holds.
func peakLiveDuring(fn func()) uint64 {
	old := debug.SetGCPercent(1)
	defer debug.SetGCPercent(old)
	// Two collections: values pooled for reuse survive the first.
	runtime.GC()
	runtime.GC()
	base := heapLiveNow()
	var peak atomic.Uint64
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-done:
				return
			default:
			}
			if live := heapLiveNow(); live > peak.Load() {
				peak.Store(live)
			}
			runtime.Gosched()
		}
	}()
	fn()
	close(done)
	<-stopped
	if peak.Load() < base {
		return 0
	}
	return peak.Load() - base
}

// heapLiveNow is the heap the last collection found live.
func heapLiveNow() uint64 {
	sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(sample)
	return sample[0].Value.Uint64()
}
